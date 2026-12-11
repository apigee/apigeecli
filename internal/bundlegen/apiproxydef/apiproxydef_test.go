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

package apiproxydef

import (
	"encoding/xml"
	"strings"
	"testing"
)

// reset clears the package-level apiProxy state.
func reset(t *testing.T) {
	t.Helper()
	apiProxy = apiProxyDef{}
}

func mustGet(t *testing.T) string {
	t.Helper()
	s, err := GetAPIProxy()
	if err != nil {
		t.Fatalf("GetAPIProxy returned error: %v", err)
	}
	return s
}

func assertContains(t *testing.T, s, sub string) {
	t.Helper()
	if !strings.Contains(s, sub) {
		t.Errorf("expected output to contain %q, got:\n%s", sub, s)
	}
}

func TestSetDisplayName(t *testing.T) {
	reset(t)
	SetDisplayName("my-proxy")
	if apiProxy.Name != "my-proxy" || apiProxy.DisplayName != "my-proxy" {
		t.Errorf("name/displayName not set: %q / %q", apiProxy.Name, apiProxy.DisplayName)
	}
	out := mustGet(t)
	assertContains(t, out, `name="my-proxy"`)
	assertContains(t, out, "<DisplayName>my-proxy</DisplayName>")
}

func TestAddProxyEndpoint(t *testing.T) {
	reset(t)
	AddProxyEndpoint("default")
	AddProxyEndpoint("secondary")
	if len(apiProxy.ProxyEndpoints.ProxyEndpoint) != 2 {
		t.Fatalf("expected 2 proxy endpoints, got %d", len(apiProxy.ProxyEndpoints.ProxyEndpoint))
	}
	out := mustGet(t)
	assertContains(t, out, "<ProxyEndpoint>default</ProxyEndpoint>")
	assertContains(t, out, "<ProxyEndpoint>secondary</ProxyEndpoint>")
}

func TestAddTargetEndpoint(t *testing.T) {
	reset(t)
	AddTargetEndpoint("default")
	AddTargetEndpoint("backend")
	if len(apiProxy.TargetEndpoints.TargetEndpoint) != 2 {
		t.Fatalf("expected 2 target endpoints, got %d", len(apiProxy.TargetEndpoints.TargetEndpoint))
	}
	out := mustGet(t)
	assertContains(t, out, "<TargetEndpoint>default</TargetEndpoint>")
	assertContains(t, out, "<TargetEndpoint>backend</TargetEndpoint>")
}

func TestAddIntegrationEndpoint(t *testing.T) {
	reset(t)
	AddIntegrationEndpoint("int1")
	assertContains(t, mustGet(t), "<IntegrationEndpoint>int1</IntegrationEndpoint>")
}

func TestAddPolicy(t *testing.T) {
	reset(t)
	AddPolicy("verify-key")
	AddPolicy("spike-arrest")
	if len(apiProxy.Policies.Policy) != 2 {
		t.Fatalf("expected 2 policies, got %d", len(apiProxy.Policies.Policy))
	}
	out := mustGet(t)
	assertContains(t, out, "<Policy>verify-key</Policy>")
	assertContains(t, out, "<Policy>spike-arrest</Policy>")
}

func TestAddPolicyDuplicate(t *testing.T) {
	reset(t)
	AddPolicy("verify-key")
	AddPolicy("verify-key")
	if len(apiProxy.Policies.Policy) != 1 {
		t.Errorf("expected duplicate policy to be ignored, got %d entries", len(apiProxy.Policies.Policy))
	}
	if n := strings.Count(mustGet(t), "<Policy>verify-key</Policy>"); n != 1 {
		t.Errorf("expected 1 policy element, got %d", n)
	}
}

func TestSetBasePath(t *testing.T) {
	reset(t)
	SetBasePath("/v1/test")
	if apiProxy.BasePaths != "/v1/test" {
		t.Errorf("unexpected base path %q", apiProxy.BasePaths)
	}
	assertContains(t, mustGet(t), "<Basepaths>/v1/test</Basepaths>")
}

func TestSetRevision(t *testing.T) {
	reset(t)
	SetRevision("3")
	if apiProxy.Revision != "3" {
		t.Errorf("unexpected revision %q", apiProxy.Revision)
	}
	assertContains(t, mustGet(t), `revision="3"`)
}

func TestSetDescription(t *testing.T) {
	reset(t)
	SetDescription("a test proxy")
	if apiProxy.Description != "a test proxy" {
		t.Errorf("unexpected description %q", apiProxy.Description)
	}
	assertContains(t, mustGet(t), "<Description>a test proxy</Description>")
}

func TestSetConfigurationVersion(t *testing.T) {
	reset(t)
	SetConfigurationVersion()
	out := mustGet(t)
	assertContains(t, out, `majorVersion="4"`)
	assertContains(t, out, `minorVersion="0"`)
}

func TestAddResource(t *testing.T) {
	reset(t)
	AddResource("script.js", "jsc")
	AddResource("helper.py", "py")
	want := []string{"jsc://script.js", "py://helper.py"}
	got := apiProxy.Resources.Resource
	if len(got) != len(want) {
		t.Fatalf("expected %d resources, got %d", len(want), len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("resource %d: got %q, want %q", i, got[i], want[i])
		}
	}
	out := mustGet(t)
	assertContains(t, out, "<Resource>jsc://script.js</Resource>")
	assertContains(t, out, "<Resource>py://helper.py</Resource>")
}

func TestSetCreatedAtAndLastModifiedAt(t *testing.T) {
	reset(t)
	SetCreatedAt()
	SetLastModifiedAt()
	if apiProxy.CreatedAt == "" || apiProxy.LastModifiedAt == "" {
		t.Errorf("timestamps not set: %q / %q", apiProxy.CreatedAt, apiProxy.LastModifiedAt)
	}
	out := mustGet(t)
	assertContains(t, out, "<CreatedAt>")
	assertContains(t, out, "<LastModifiedAt>")
}

func TestGetAPIProxy(t *testing.T) {
	reset(t)
	SetDisplayName("full-proxy")
	SetRevision("1")
	SetDescription("desc")
	SetBasePath("/full")
	SetConfigurationVersion()
	AddPolicy("p1")
	AddProxyEndpoint("default")
	AddTargetEndpoint("default")
	AddResource("x.js", "jsc")

	out := mustGet(t)
	if !strings.HasPrefix(out, "<APIProxy") {
		t.Errorf("expected output to start with <APIProxy, got %q", out)
	}
	assertContains(t, out, "</APIProxy>")

	// Output must round-trip as valid XML.
	var parsed apiProxyDef
	if err := xml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not valid XML: %v", err)
	}
	if parsed.Name != "full-proxy" || parsed.Revision != "1" || parsed.BasePaths != "/full" {
		t.Errorf("round trip mismatch: %+v", parsed)
	}
}

func TestGetAPIProxyEmpty(t *testing.T) {
	reset(t)
	out := mustGet(t)
	assertContains(t, out, "<APIProxy")
	assertContains(t, out, `name=""`)
}

func TestStateIsolationBetweenTests(t *testing.T) {
	reset(t)
	SetDisplayName("one")
	reset(t)
	if apiProxy.Name != "" || len(apiProxy.Policies.Policy) != 0 {
		t.Errorf("state not reset: %+v", apiProxy)
	}
}

func TestSetDescriptionWithMarshal(t *testing.T) {
	input := `<APIProxy name="p" revision="1"><Description>existing</Description></APIProxy>`
	out, err := SetDescriptionWithMarshal([]byte(input), "added")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := string(out)
	assertContains(t, s, "<Description>existing added</Description>")
	assertContains(t, s, `name="p"`)
	assertContains(t, s, `revision="1"`)
}

func TestSetDescriptionWithMarshalEmptyDescription(t *testing.T) {
	input := `<APIProxy name="p" revision="2"></APIProxy>`
	out, err := SetDescriptionWithMarshal([]byte(input), "brand new")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, string(out), "<Description>brand new</Description>")
}

func TestSetDescriptionWithMarshalInvalidXML(t *testing.T) {
	out, err := SetDescriptionWithMarshal([]byte("<APIProxy name="), "x")
	if err == nil {
		t.Error("expected error for invalid XML")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %q", out)
	}
}

func TestSetDescriptionWithMarshalEmptyInput(t *testing.T) {
	_, err := SetDescriptionWithMarshal([]byte(""), "x")
	if err == nil {
		t.Error("expected error for empty input")
	}
}

func TestSetDescriptionWithMarshalWrongRoot(t *testing.T) {
	_, err := SetDescriptionWithMarshal([]byte(`<Other name="p"/>`), "x")
	if err == nil {
		t.Error("expected error for wrong root element")
	}
}
