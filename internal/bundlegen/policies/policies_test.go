// Copyright 2020 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package policies

import (
	"strings"
	"testing"
)

func assertContains(t *testing.T, got string, wants ...string) {
	t.Helper()
	if got == "" {
		t.Fatal("expected non-empty policy string")
	}
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("expected policy to contain %q\ngot:\n%s", w, got)
		}
	}
}

func assertNotContains(t *testing.T, got string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(got, u) {
			t.Errorf("expected policy not to contain %q\ngot:\n%s", u, got)
		}
	}
}

func TestAddSetIntegrationRequestPolicy(t *testing.T) {
	got := AddSetIntegrationRequestPolicy("my-integration", "api_trigger/my_trigger")
	assertContains(t, got,
		"<SetIntegrationRequest",
		"</SetIntegrationRequest>",
		"<IntegrationName>my-integration</IntegrationName>",
		"<ApiTrigger>api_trigger/api_trigger/my_trigger</ApiTrigger>",
		"<ProjectId ref=\"organization.name\"/>",
	)
	assertNotContains(t, got, "integration_name", "replace_API_1")
}

func TestAddSetIntegrationRequestPolicyTrigger(t *testing.T) {
	got := AddSetIntegrationRequestPolicy("int1", "trigger1")
	assertContains(t, got,
		"<IntegrationName>int1</IntegrationName>",
		"<ApiTrigger>api_trigger/trigger1</ApiTrigger>",
	)
}

func TestAddSetIntegrationRequestPolicyEmpty(t *testing.T) {
	got := AddSetIntegrationRequestPolicy("", "")
	assertContains(t, got, "<IntegrationName></IntegrationName>", "<ApiTrigger>api_trigger/</ApiTrigger>")
}

func TestAddOpenAPIValidatePolicy(t *testing.T) {
	got := AddOpenAPIValidatePolicy("petstore.yaml")
	assertContains(t, got,
		"<OASValidation",
		"</OASValidation>",
		"<Source>request</Source>",
		"<OASResource>oas://petstore.yaml</OASResource>",
	)
	assertNotContains(t, got, "{PolicyName}")
}

func TestAddOpenAPIValidatePolicyEmptyName(t *testing.T) {
	got := AddOpenAPIValidatePolicy("")
	assertContains(t, got, "<OASResource>oas://</OASResource>")
}

func TestAddVerifyApiKeyPolicy(t *testing.T) {
	tests := []struct {
		name       string
		location   string
		policy     string
		keyName    string
		want       []string
		wantNoneOf []string
	}{
		{
			name: "query", location: "query", policy: "1", keyName: "apikey",
			want:       []string{"<APIKey ref=\"request.queryparam.apikey\"/>", "name=\"Verify-API-Key-1\""},
			wantNoneOf: []string{"request.header."},
		},
		{
			name: "header", location: "header", policy: "hdr", keyName: "x-api-key",
			want:       []string{"<APIKey ref=\"request.header.x-api-key\"/>", "name=\"Verify-API-Key-hdr\"", "<DisplayName>Verify-API-Key-hdr</DisplayName>"},
			wantNoneOf: []string{"request.queryparam."},
		},
		{
			name: "unknown location defaults to header", location: "cookie", policy: "c", keyName: "k",
			want: []string{"<APIKey ref=\"request.header.k\"/>"},
		},
		{
			name: "empty location defaults to header", location: "", policy: "e", keyName: "key",
			want: []string{"<APIKey ref=\"request.header.key\"/>"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := AddVerifyApiKeyPolicy(tc.location, tc.policy, tc.keyName)
			assertContains(t, got, append(tc.want, "<VerifyAPIKey", "</VerifyAPIKey>")...)
			assertNotContains(t, got, tc.wantNoneOf...)
		})
	}
}

func TestAddSpikeArrestPolicy(t *testing.T) {
	tests := []struct {
		name          string
		policyName    string
		identifierRef string
		rateRef       string
		rateLiteral   string
		want          []string
		notWant       []string
	}{
		{
			name: "defaults", policyName: "SA-1",
			want:    []string{"name=\"SA-1\"", "<Rate>1ps</Rate>", "<Identifier/>"},
			notWant: []string{"Spike-Arrest-1"},
		},
		{
			name: "rate literal", policyName: "SA-2", rateLiteral: "10pm",
			want:    []string{"<Rate>10pm</Rate>"},
			notWant: []string{"<Rate>1ps</Rate>"},
		},
		{
			name: "rate ref", policyName: "SA-3", rateRef: "my.rate",
			want:    []string{"<Rate ref=\"my.rate\"/>"},
			notWant: []string{"<Rate>1ps</Rate>"},
		},
		{
			name: "literal wins over ref", policyName: "SA-4", rateRef: "my.rate", rateLiteral: "5ps",
			want:    []string{"<Rate>5ps</Rate>"},
			notWant: []string{"my.rate"},
		},
		{
			name: "identifier ref", policyName: "SA-5", identifierRef: "request.header.x-id",
			want:    []string{"<Identifier ref=\"request.header.x-id\"/>"},
			notWant: []string{"<Identifier/>"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := AddSpikeArrestPolicy(tc.policyName, tc.identifierRef, tc.rateRef, tc.rateLiteral)
			assertContains(t, got, append(tc.want, "<SpikeArrest", "</SpikeArrest>", "<UseEffectiveCount>true</UseEffectiveCount>")...)
			assertNotContains(t, got, tc.notWant...)
		})
	}
}

func TestAddQuotaPolicy(t *testing.T) {
	tests := []struct {
		name    string
		call    func() string
		want    []string
		notWant []string
	}{
		{
			name: "defaults keep template refs but drop identifier",
			call: func() string { return AddQuotaPolicy("Q1", "", "", "", "", "", "", "", "", "") },
			want: []string{
				"name=\"Q1\"",
				"<Allow count=\"1000000000000\"/>",
				"<Interval ref=\"quota.interval\"/>",
				"<TimeUnit ref=\"quota.unit\"/>",
				"<Distributed>true</Distributed>",
			},
			notWant: []string{"quota.identifier", "Quota-1", "UseQuotaConfigInAPIProduct"},
		},
		{
			name: "use quota config in api product",
			call: func() string { return AddQuotaPolicy("Q2", "my-step", "", "", "", "", "", "", "", "") },
			want: []string{
				"name=\"Q2\"",
				"<UseQuotaConfigInAPIProduct stepName=\"my-step\"/>",
			},
			notWant: []string{"<Allow", "<Interval", "<TimeUnit", "<Identifier"},
		},
		{
			name: "step name ignores other args",
			call: func() string {
				return AddQuotaPolicy("Q3", "s", "a.ref", "5", "i.ref", "1", "t.ref", "minute", "id.ref", "id")
			},
			want:    []string{"stepName=\"s\""},
			notWant: []string{"a.ref", "i.ref", "t.ref", "id.ref"},
		},
		{
			name: "all literals",
			call: func() string { return AddQuotaPolicy("Q4", "", "", "100", "", "1", "", "minute", "", "client") },
			want: []string{
				"<Allow count=\"100\"/>",
				"<Interval>1</Interval>",
				"<TimeUnit>minute</TimeUnit>",
				"<Identifier>client</Identifier>",
			},
			notWant: []string{"quota.interval", "quota.unit", "quota.identifier"},
		},
		{
			name: "all refs",
			call: func() string {
				return AddQuotaPolicy("Q5", "", "allow.ref", "", "interval.ref", "", "unit.ref", "", "ident.ref", "")
			},
			want: []string{
				"<Allow countRef=\"allow.ref\"/>",
				"<Interval ref=\"interval.ref\"/>",
				"<TimeUnit ref=\"unit.ref\"/>",
				"<Identifier ref=\"ident.ref\"/>",
			},
			notWant: []string{"1000000000000", "quota.interval", "quota.unit", "quota.identifier"},
		},
		{
			name: "ref wins over literal",
			call: func() string {
				return AddQuotaPolicy("Q6", "", "allow.ref", "5", "interval.ref", "1", "unit.ref", "hour", "ident.ref", "id")
			},
			want: []string{
				"<Allow countRef=\"allow.ref\"/>",
				"<Interval ref=\"interval.ref\"/>",
				"<TimeUnit ref=\"unit.ref\"/>",
				"<Identifier ref=\"ident.ref\"/>",
			},
			notWant: []string{"count=\"5\"", "<Interval>1</Interval>", "<TimeUnit>hour</TimeUnit>", "<Identifier>id</Identifier>"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.call()
			assertContains(t, got, append(tc.want, "<Quota ", "</Quota>")...)
			assertNotContains(t, got, tc.notWant...)
		})
	}
}

func TestAddOAuth2Policy(t *testing.T) {
	t.Run("no scope", func(t *testing.T) {
		got := AddOAuth2Policy("")
		assertContains(t, got,
			"<OAuthV2", "</OAuthV2>",
			"<Operation>VerifyAccessToken</Operation>",
			"<GenerateResponse enabled=\"true\"/>",
		)
		assertNotContains(t, got, "<Scope")
	})
	t.Run("with scope", func(t *testing.T) {
		got := AddOAuth2Policy("read write")
		assertContains(t, got, "<Scope>read write</Scope>", "<Operation>VerifyAccessToken</Operation>")
		assertNotContains(t, got, "<Scope/>")
	})
}

func TestAddCORSPolicy(t *testing.T) {
	got := AddCORSPolicy()
	assertContains(t, got,
		"<CORS", "</CORS>",
		"name=\"Add-CORS\"",
		"<AllowOrigins>{request.header.origin}</AllowOrigins>",
		"<AllowMethods>",
		"<AllowHeaders>",
		"<GeneratePreflightResponse>true</GeneratePreflightResponse>",
	)
	if got != AddCORSPolicy() {
		t.Error("AddCORSPolicy should be deterministic")
	}
}

func TestAddSetTargetEndpointRef(t *testing.T) {
	got := AddSetTargetEndpointRef("my.target.var")
	assertContains(t, got,
		"<AssignMessage", "</AssignMessage>",
		"<Name>target.url</Name>",
		"<Ref>my.target.var</Ref>",
	)
	assertNotContains(t, got, "dynamic.target.url")
}

func TestAddSetTargetEndpointRefEmpty(t *testing.T) {
	got := AddSetTargetEndpointRef("")
	assertContains(t, got, "<Ref></Ref>")
}

func TestAddSetTargetEndpoint(t *testing.T) {
	t.Run("constant address", func(t *testing.T) {
		got := AddSetTargetEndpoint("Set-Target-A", "https://example.com/api", "CONSTANT_ADDRESS")
		assertContains(t, got,
			"name=\"Set-Target-A\"",
			"<Name>target.copy.pathsuffix</Name>",
			"<Name>target.url</Name>",
			"<Value>https://example.com/api</Value>",
			"<Value>false</Value>",
			"<AssignTo createNew=\"false\" transport=\"http\" type=\"request\"/>",
		)
		assertNotContains(t, got, "<Template>", "<ReplacePathSuffix/>", "<ReplaceTarget/>")
	})
	t.Run("append path translation", func(t *testing.T) {
		got := AddSetTargetEndpoint("Set-Target-B", "https://example.com", "APPEND_PATH_TO_ADDRESS")
		assertContains(t, got,
			"name=\"Set-Target-B\"",
			"<Template>{target.url}{proxy.basepath}{proxy.pathsuffix}</Template>",
		)
		assertNotContains(t, got, "target.copy.pathsuffix", "https://example.com", "<ReplacePathSuffix/>", "<ReplaceTarget/>")
	})
	t.Run("empty translation uses template", func(t *testing.T) {
		got := AddSetTargetEndpoint("Set-Target-C", "https://example.com", "")
		assertContains(t, got, "<Template>")
	})
}

func TestAddGraphQLPolicy(t *testing.T) {
	t.Run("default action", func(t *testing.T) {
		got := AddGraphQLPolicy("api", "", "my.graphql")
		assertContains(t, got,
			"<GraphQL", "</GraphQL>",
			"name=\"Validate-api-Schema\"",
			"<Action>parse</Action>",
			"<ResourceURL>graphql://my.graphql</ResourceURL>",
			"<OperationType>query</OperationType>",
		)
	})
	t.Run("custom action", func(t *testing.T) {
		got := AddGraphQLPolicy("api", "verify", "schema2.graphql")
		assertContains(t, got,
			"<Action>verify</Action>",
			"graphql://schema2.graphql",
		)
		assertNotContains(t, got, "<Action>parse</Action>")
	})
}

func TestAddVerifyJWTPolicy(t *testing.T) {
	t.Run("default source", func(t *testing.T) {
		got := AddVerifyJWTPolicy("JWT-1", "https://example.com/jwks.json", "issuer.example.com", "aud1", "")
		assertContains(t, got,
			"<VerifyJWT name=\"JWT-1\">",
			"<DisplayName>JWT-1</DisplayName>",
			"<JWKS uri=\"https://example.com/jwks.json\"/>",
			"<Issuer>issuer.example.com</Issuer>",
			"<Audience>aud1</Audience>",
			"<Source>request.header.authorization</Source>",
			"<Algorithm>RS256</Algorithm>",
		)
		assertNotContains(t, got, "SECURITY_POLICY_NAME", "JWT_JWKS", "JWT_ISSUER", "JWT_AUDIENCE")
	})
	t.Run("custom source", func(t *testing.T) {
		got := AddVerifyJWTPolicy("JWT-2", "jwks", "iss", "aud", "request.queryparam.token")
		assertContains(t, got, "<Source>request.queryparam.token</Source>")
		assertNotContains(t, got, "request.header.authorization")
	})
}

func TestAddRaiseFaultPolicy(t *testing.T) {
	got := AddRaiseFaultPolicy()
	assertContains(t, got,
		"<RaiseFault", "</RaiseFault>",
		"name=\"Raise-Fault-Unknown-Request\"",
		"<StatusCode>400</StatusCode>",
		"<ReasonPhrase>Bad Request</ReasonPhrase>",
		"invalid_request",
		"<FaultResponse>",
	)
}

func TestAddExtractJwtQueryPolicy(t *testing.T) {
	got := AddExtractJwtQueryPolicy("Extract-Token", "access_token")
	assertContains(t, got,
		"<ExtractVariables",
		"</ExtractVariables>",
		"name=\"Extract-Token\"",
		"<DisplayName>Extract-Token</DisplayName>",
		"<QueryParam name=\"access_token\">",
		"<Pattern ignoreCase=\"true\">{tokenVar}</Pattern>",
		"<Source>request</Source>",
	)
	assertNotContains(t, got, "Extract-JWT", "name=\"jwt\"")
}

func TestAddExtractJwtHeaderPolicy(t *testing.T) {
	got := AddExtractJwtHeaderPolicy("Extract-Hdr", "Authorization", "Bearer")
	assertContains(t, got,
		"<ExtractVariables",
		"</ExtractVariables>",
		"name=\"Extract-Hdr\"",
		"<Header name=\"Authorization\">",
		"<Pattern ignoreCase=\"true\">Bearer {tokenVar}</Pattern>",
	)
	assertNotContains(t, got, "Extract-JWT", "header-name", "value_prefix")
}

func TestAddExtractJwtHeaderPolicyEmptyPrefix(t *testing.T) {
	got := AddExtractJwtHeaderPolicy("E", "X-Token", "")
	assertContains(t, got, "<Header name=\"X-Token\">", "<Pattern ignoreCase=\"true\"> {tokenVar}</Pattern>")
}

func TestAddSetAuthVarPolicy(t *testing.T) {
	t.Run("true", func(t *testing.T) {
		got := AddSetAuthVarPolicy(true)
		assertContains(t, got,
			"<AssignMessage", "</AssignMessage>",
			"name=\"Set-Auth-Var\"",
			"<Name>auth-var</Name>",
			"<Value>true</Value>",
		)
		assertNotContains(t, got, "<Value>false</Value>")
	})
	t.Run("false", func(t *testing.T) {
		got := AddSetAuthVarPolicy(false)
		assertContains(t, got, "<Name>auth-var</Name>", "<Value>false</Value>")
		assertNotContains(t, got, "<Value>true</Value>")
	})
}

func TestAddCopyAuthHeaderPolicy(t *testing.T) {
	got := AddCopyAuthHeaderPolicy()
	assertContains(t, got,
		"<AssignMessage", "</AssignMessage>",
		"name=\"Copy-Auth-Var\"",
		"<Header name=\"X-Forwarded-Authorization\">{request.header.authorization}</Header>",
		"<AssignTo createNew=\"false\" transport=\"http\" type=\"request\"/>",
	)
}

func TestEnableCopyAuthPolicyAndIsCopyAuthEnabled(t *testing.T) {
	orig := copyAuth
	defer func() { copyAuth = orig }()

	copyAuth = false
	if IsCopyAuthEnabled() {
		t.Fatal("expected copy auth to be disabled initially")
	}
	EnableCopyAuthPolicy()
	if !IsCopyAuthEnabled() {
		t.Fatal("expected copy auth to be enabled after EnableCopyAuthPolicy")
	}
	// Idempotent.
	EnableCopyAuthPolicy()
	if !IsCopyAuthEnabled() {
		t.Fatal("expected copy auth to remain enabled")
	}
}

func TestAllPoliciesHaveXMLHeader(t *testing.T) {
	outputs := map[string]string{
		"SetIntegrationRequest": AddSetIntegrationRequestPolicy("i", "t"),
		"OpenAPIValidate":       AddOpenAPIValidatePolicy("spec"),
		"VerifyApiKey":          AddVerifyApiKeyPolicy("query", "1", "apikey"),
		"SpikeArrest":           AddSpikeArrestPolicy("s", "", "", ""),
		"Quota":                 AddQuotaPolicy("q", "", "", "", "", "", "", "", "", ""),
		"QuotaStep":             AddQuotaPolicy("q", "step", "", "", "", "", "", "", "", ""),
		"OAuth2":                AddOAuth2Policy(""),
		"CORS":                  AddCORSPolicy(),
		"TargetRef":             AddSetTargetEndpointRef("ref"),
		"Target":                AddSetTargetEndpoint("n", "https://e", "CONSTANT_ADDRESS"),
		"GraphQL":               AddGraphQLPolicy("n", "", "s.graphql"),
		"VerifyJWT":             AddVerifyJWTPolicy("n", "j", "i", "a", ""),
		"RaiseFault":            AddRaiseFaultPolicy(),
		"ExtractQuery":          AddExtractJwtQueryPolicy("n", "q"),
		"ExtractHeader":         AddExtractJwtHeaderPolicy("n", "h", "p"),
		"SetAuthVar":            AddSetAuthVarPolicy(true),
		"CopyAuthHeader":        AddCopyAuthHeaderPolicy(),
	}
	for name, out := range outputs {
		t.Run(name, func(t *testing.T) {
			if !strings.HasPrefix(out, "<?xml version=\"1.0\"") {
				t.Errorf("expected XML declaration, got: %.60s", out)
			}
		})
	}
}
