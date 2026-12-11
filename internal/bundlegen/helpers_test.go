// Copyright 2024 Google LLC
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

package bundlegen

import (
	"internal/clilog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi2"
	"github.com/pb33f/libopenapi/orderedmap"
	"gopkg.in/yaml.v3"
)

func TestMain(m *testing.M) {
	// loggers are nil until initialized; production code logs unconditionally
	clilog.Init(false, false, true, true)
	os.Exit(m.Run())
}

const testSpecV3 = `openapi: 3.0.3
info:
  title: Test API
  description: A test API
  version: 1.0.0
servers:
  - url: https://api.example.com/v1
security:
  - apikey: []
paths:
  /pets/{petId}:
    get:
      operationId: getPet
      description: get a pet
      responses:
        "200":
          description: ok
    delete:
      responses:
        "200":
          description: ok
  /pets:
    post:
      responses:
        "200":
          description: ok
    put:
      responses:
        "200":
          description: ok
    patch:
      responses:
        "200":
          description: ok
    head:
      responses:
        "200":
          description: ok
    options:
      responses:
        "200":
          description: ok
    trace:
      responses:
        "200":
          description: ok
components:
  securitySchemes:
    apikey:
      type: apiKey
      in: header
      name: x-api-key
`

func writeTempFile(t *testing.T, name string, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func resetSecuritySchemes() {
	securitySchemesList = securitySchemesListDef{}
}

func yamlNode(t *testing.T, s string) *yaml.Node {
	t.Helper()
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(s), &n); err != nil {
		t.Fatal(err)
	}
	return &n
}

func TestReplacePathWithWildCard(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"/pets", "/pets"},
		{"/pets/{petId}", "/pets/*"},
		{"/a/{b}/c/{d}", "/a/*/c/*"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := replacePathWithWildCard(tt.in); got != tt.want {
			t.Errorf("replacePathWithWildCard(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestGetConditionString(t *testing.T) {
	got := getConditionString("/pets/{id}", "get")
	want := `(proxy.pathsuffix MatchesPath "/pets/*") and (request.verb = "GET")`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	got = getConditionString("/pets", "post")
	want = `(proxy.pathsuffix MatchesPath "/pets") and (request.verb = "POST")`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestIsFileYaml(t *testing.T) {
	tests := map[string]bool{
		"a.yaml": true,
		"a.yml":  true,
		"a.json": false,
		"a":      false,
	}
	for name, want := range tests {
		if got := isFileYaml(name); got != want {
			t.Errorf("isFileYaml(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestLoadDocumentAndModelVersion(t *testing.T) {
	dir := writeTempFile(t, "spec.yaml", testSpecV3)
	contents, err := LoadDocument(dir, "", "spec.yaml", true)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != testSpecV3 {
		t.Error("returned contents differ from file contents")
	}
	if v := GetModelVersion(); v != "3.0.3" {
		t.Errorf("GetModelVersion() = %q, want 3.0.3", v)
	}
}

func TestLoadDocumentErrors(t *testing.T) {
	if _, err := LoadDocument(t.TempDir(), "", "missing.yaml", false); err == nil {
		t.Error("expected error for missing file")
	}
	dir := writeTempFile(t, "bad.yaml", "openapi: [unterminated\n  : :")
	if _, err := LoadDocument(dir, "", "bad.yaml", false); err == nil {
		t.Error("expected error for malformed spec")
	}
}

func TestGenerateAPIProxyDefFromOASv2(t *testing.T) {
	resetSecuritySchemes()
	dir := writeTempFile(t, "spec.yaml", testSpecV3)
	if _, err := LoadDocument(dir, "", "spec.yaml", false); err != nil {
		t.Fatal(err)
	}
	opts := TargetOptions{HttpBackend: HttpBackendOptions{TargetURL: "https://backend.example.com"}}
	if err := GenerateAPIProxyDefFromOASv2("test", "desc", "", "spec.yaml", false, true, opts); err != nil {
		t.Fatal(err)
	}
	if len(GetSecuritySchemesList()) == 0 {
		t.Error("expected security schemes to be loaded")
	}
}

func TestGenerateAPIProxyDefFromOASv2Variants(t *testing.T) {
	dir := writeTempFile(t, "spec.yaml", testSpecV3)
	if _, err := LoadDocument(dir, "", "spec.yaml", false); err != nil {
		t.Fatal(err)
	}
	cases := map[string]TargetOptions{
		"server name": {HttpBackend: HttpBackendOptions{TargetServerName: "ts1"}},
		"spec url":    {},
		"url ref": {HttpBackend: HttpBackendOptions{
			TargetURL: "https://b.example.com", OasTargetURLRef: "request.header.target"}},
		"integration": {IntegrationBackend: IntegrationBackendOptions{
			IntegrationName: "i", TriggerName: "t"}},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			resetSecuritySchemes()
			if err := GenerateAPIProxyDefFromOASv2("test", "", "/base", "spec.yaml", true, false, opts); err != nil {
				t.Fatal(err)
			}
		})
	}
	if !GenerateSetTargetPolicy() {
		t.Error("expected GenerateSetTargetPolicy to be true after OasTargetURLRef was set")
	}
}

func TestGenerateAPIProxyDefFromOASv2MissingBasePath(t *testing.T) {
	spec := strings.Replace(testSpecV3, "https://api.example.com/v1", "https://api.example.com", 1)
	dir := writeTempFile(t, "spec.yaml", spec)
	if _, err := LoadDocument(dir, "", "spec.yaml", false); err != nil {
		t.Fatal(err)
	}
	err := GenerateAPIProxyDefFromOASv2("test", "", "", "spec.yaml", true, false, TargetOptions{})
	if err == nil {
		t.Error("expected error for missing base path")
	}
}

func TestGenerateAPIProxyDefFromOASv2InvalidTargetURL(t *testing.T) {
	dir := writeTempFile(t, "spec.yaml", testSpecV3)
	if _, err := LoadDocument(dir, "", "spec.yaml", false); err != nil {
		t.Fatal(err)
	}
	opts := TargetOptions{HttpBackend: HttpBackendOptions{TargetURL: "http://[::1"}}
	if err := GenerateAPIProxyDefFromOASv2("test", "", "", "spec.yaml", true, false, opts); err == nil {
		t.Error("expected error for invalid target url")
	}
}

func TestGenerateAPIProxyDefFromOASv2WithExtensions(t *testing.T) {
	spec := testSpecV3 + `x-google-ratelimit:
  - name: rl1
    identifier-ref: request.header.id
    rate-literal: 10ps
x-google-quota:
  - name: q1
    allow-literal: "100"
    interval-literal: "1"
    timeunit-literal: minute
`
	dir := writeTempFile(t, "spec.yaml", spec)
	if _, err := LoadDocument(dir, "", "spec.yaml", false); err != nil {
		t.Fatal(err)
	}
	resetSecuritySchemes()
	if err := GenerateAPIProxyDefFromOASv2("test", "", "", "spec.yaml", true, false, TargetOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := GetSpikeArrestPolicies()["rl1"]; !ok {
		t.Error("expected spike arrest policy rl1")
	}
	if _, ok := GetQuotaPolicies()["q1"]; !ok {
		t.Error("expected quota policy q1")
	}
}

func TestGetEndpointv2(t *testing.T) {
	if _, err := getEndpointv2(nil); err == nil {
		t.Error("expected error for nil servers")
	}
}

func TestReadScopesv2(t *testing.T) {
	scopes := orderedmap.New[string, string]()
	if got := readScopesv2(scopes); got != "" {
		t.Errorf("got %q, want empty", got)
	}
	scopes.Set("read", "read access")
	scopes.Set("write", "write access")
	if got := readScopesv2(scopes); got != "write read" {
		t.Errorf("got %q, want %q", got, "write read")
	}
}

func TestSpikeArrestDefinitionv2(t *testing.T) {
	good := yamlNode(t, `
- name: sa1
  identifier-ref: request.header.x
  rate-literal: 5ps
- name: sa2
  identifier-ref: request.header.y
  rate-ref: request.header.rate
`)
	got, err := getSpikeArrestDefinitionv2(good)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got[0].SpikeArrestEnabled {
		t.Errorf("unexpected result: %+v", got)
	}

	bad := []string{
		"- identifier-ref: x\n  rate-literal: 1ps\n",
		"- name: a\n  rate-literal: 1ps\n",
		"- name: a\n  identifier-ref: x\n",
		"name: notalist\n",
	}
	for _, b := range bad {
		if _, err := getSpikeArrestDefinitionv2(yamlNode(t, b)); err == nil {
			t.Errorf("expected error for %q", b)
		}
	}
}

func TestQuotaDefinitionv2(t *testing.T) {
	good := yamlNode(t, `
- name: qa
  allow-literal: "10"
  interval-literal: "1"
  timeunit-literal: minute
  identifier-ref: request.header.id
- name: qb
  allow-ref: request.header.allow
  interval-ref: request.header.interval
  timeunit-ref: request.header.unit
  identifier-literal: abc
- name: qc
  useQuotaConfigInAPIProduct: step1
`)
	got, err := getQuotaDefinitionv2(good)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].QuotaName != "qa" || got[2].QuotaConfigStepName != "step1" {
		t.Errorf("unexpected result: %+v", got)
	}

	bad := []string{
		"- allow-literal: '1'\n",
		"- name: a\n  interval-literal: '1'\n  timeunit-literal: minute\n",
		"- name: a\n  allow-literal: '1'\n  timeunit-literal: minute\n",
		"- name: a\n  allow-literal: '1'\n  interval-literal: '1'\n",
		"name: notalist\n",
	}
	for _, b := range bad {
		if _, err := getQuotaDefinitionv2(yamlNode(t, b)); err == nil {
			t.Errorf("expected error for %q", b)
		}
	}
}

func TestSecurityTypeLookup(t *testing.T) {
	resetSecuritySchemes()
	if got := getSecurityType("none"); got.SchemeName != "" {
		t.Errorf("expected empty scheme, got %+v", got)
	}
	securitySchemesList.SecuritySchemes = []securitySchemesDef{
		{SchemeName: "k"}, {SchemeName: "j"},
	}
	if got := getSecurityType("k"); got.SchemeName != "k" {
		t.Errorf("got %+v", got)
	}
	enableSecurityPolicy("k", "apikey")
	enableSecurityPolicy("j", "jwt")
	enableSecurityPolicy("j", "other")
	l := GetSecuritySchemesList()
	if !l[0].APIKeyPolicy.APIKeyPolicyEnabled || l[0].JWTPolicy.JWTPolicyEnabled {
		t.Errorf("unexpected scheme k: %+v", l[0])
	}
	if !l[1].JWTPolicy.JWTPolicyEnabled || l[1].APIKeyPolicy.APIKeyPolicyEnabled {
		t.Errorf("unexpected scheme j: %+v", l[1])
	}

	reqs := openapi2.SecurityRequirements{{"j": {}}}
	if got := getSwaggerSecurityRequirements(reqs); got.SchemeName != "j" {
		t.Errorf("got %+v", got)
	}
	if got := getSwaggerSecurityRequirements(nil); got.SchemeName != "" {
		t.Errorf("got %+v", got)
	}
	resetSecuritySchemes()
}

func TestLoadSecurityDefinition(t *testing.T) {
	apiKey := loadSecurityDefinition("k", openapi2.SecurityScheme{Type: "apiKey", In: "query", Name: "key"})
	if apiKey.SchemeName != "k" || !apiKey.APIKeyPolicy.APIKeyPolicyEnabled ||
		apiKey.APIKeyPolicy.APIKeyLocation != "query" || apiKey.APIKeyPolicy.APIKeyName != "key" {
		t.Errorf("unexpected apikey scheme: %+v", apiKey)
	}

	oauth := loadSecurityDefinition("o", openapi2.SecurityScheme{
		Type: "oauth2",
		Extensions: map[string]interface{}{
			"x-google-audiences":     "aud1",
			"x-google-issuer":        "iss1",
			"x-google-jwks_uri":      "https://example.com/jwks",
			"x-google-jwt-locations": `[{"header":"Authorization"}]`,
		},
	})
	jwt := oauth.JWTPolicy
	if oauth.SchemeName != "o" || jwt.Audience != "aud1" || jwt.Issuer != "iss1" ||
		jwt.JwkUri != "https://example.com/jwks" || jwt.Source != "tokenVar" ||
		jwt.Location["header"] != "Authorization" {
		t.Errorf("unexpected oauth scheme: %+v", oauth)
	}

	if other := loadSecurityDefinition("x", openapi2.SecurityScheme{Type: "basic"}); other.SchemeName != "" {
		t.Errorf("expected empty scheme, got %+v", other)
	}

	resetSecuritySchemes()
	loadSwaggerSecurityRequirements(map[string]*openapi2.SecurityScheme{
		"k": {Type: "apiKey", In: "header", Name: "h"},
	})
	if len(GetSecuritySchemesList()) != 1 {
		t.Errorf("expected 1 scheme, got %d", len(GetSecuritySchemesList()))
	}
	resetSecuritySchemes()
}

func TestParseBackendExtension(t *testing.T) {
	if _, err := parseBackendExtension("notamap", false); err == nil {
		t.Error("expected error for non-map input")
	}

	b, err := parseBackendExtension(map[string]interface{}{
		"address":      "https://backend.example.com",
		"jwt_audience": "aud",
		"deadline":     30,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if b.Address != "https://backend.example.com" || b.Deadline != 30 ||
		b.JwtAudience == "" {
		t.Errorf("unexpected backend: %+v", b)
	}

	b, err = parseBackendExtension(map[string]interface{}{"address": "https://x.example.com"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if b.JwtAudience != "https://x.example.com" {
		t.Errorf("expected jwt audience to default to address, got %q", b.JwtAudience)
	}

	b, err = parseBackendExtension(map[string]interface{}{"address": ""}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !b.DisableAuth {
		t.Error("expected auth disabled when address is missing")
	}

	_, err = parseBackendExtension(map[string]interface{}{
		"address": "https://x.example.com", "jwt_audience": "a", "disable_auth": true,
	}, false)
	if err == nil {
		t.Error("expected error when both jwt_audience and disable_auth are set")
	}

	_, err = parseBackendExtension(map[string]interface{}{
		"address": "https://x.example.com", "path_transalation": "BOGUS",
	}, false)
	if err == nil {
		t.Error("expected error for invalid path translation")
	}
	b, err = parseBackendExtension(map[string]interface{}{
		"address": "https://x.example.com", "path_transalation": "CONSTANT_ADDRESS",
	}, false)
	if err != nil || b.PathTranslation != "CONSTANT_ADDRESS" {
		t.Errorf("unexpected result: %+v, %v", b, err)
	}
}

func TestParseApiExtension(t *testing.T) {
	got, err := parseApiExtension(`"my-api"`)
	if err != nil || got != "my-api" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err = parseApiExtension(""); err == nil {
		t.Error("expected error for empty name")
	}
}

func TestParseManagementExtension(t *testing.T) {
	quotaList = nil
	if err := parseManagementExtension("bad"); err == nil {
		t.Error("expected error for non-map")
	}
	if err := parseManagementExtension(map[string]interface{}{"quota": "bad"}); err == nil {
		t.Error("expected error for bad quota")
	}
	err := parseManagementExtension(map[string]interface{}{
		"quota": map[string]interface{}{
			"limits": []interface{}{
				map[string]interface{}{
					"name":   "limit1",
					"metric": "m1",
					"unit":   "1/min/{project}",
					"values": map[string]interface{}{"STANDARD": 100.0},
				},
			},
		},
		"metrics": []interface{}{
			map[string]interface{}{
				"metrics": []interface{}{
					map[string]interface{}{"name": "m1", "displayName": "M1"},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(quotaList) != 1 || quotaList[0].QuotaName != "m1" || quotaList[0].QuotaAllowLiteral != "100" {
		t.Fatalf("unexpected quota list: %+v", quotaList)
	}

	// parseQuotaExtension matches against the definition above
	q, err := parseQuotaExtension(map[string]interface{}{
		"x": map[string]interface{}{"m1": 50},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !q.QuotaEnabled || q.QuotaAllowLiteral != "50" {
		t.Errorf("unexpected quota: %+v", q)
	}
	if _, ok := GetQuotaPolicies()["m1"]; !ok {
		t.Error("expected quota policy content for m1")
	}
	if _, err = parseQuotaExtension(map[string]interface{}{"x": map[string]interface{}{"nomatch": 1}}); err == nil {
		t.Error("expected error for unmatched quota")
	}
	if _, err = parseQuotaExtension("bad"); err == nil {
		t.Error("expected error for non-map quota")
	}
	quotaList = nil
}

func TestAMPolicyAccessors(t *testing.T) {
	setAMPolicy("p1", "<xml/>")
	if got := GetAMPolicies()["p1"]; got != "<xml/>" {
		t.Errorf("got %q", got)
	}
	_ = GetGoogleApiName()
	_ = GetAllowDefinition()
}

func TestAddBackend(t *testing.T) {
	if err := addBackend(backendDef{}); err == nil {
		t.Error("expected error for missing address")
	}
	if err := addBackend(backendDef{Address: "https://a.example.com", JwtAudience: "aud", Deadline: 5}); err != nil {
		t.Error(err)
	}
	// second call exercises the "already exists" branch
	if err := addBackend(backendDef{Address: "https://a.example.com", JwtAudience: "aud"}); err != nil {
		t.Error(err)
	}
	if err := addBackend(backendDef{Address: "https://a.example.com", Deadline: 5}); err != nil {
		t.Error(err)
	}
	if err := addBackend(backendDef{Address: "https://a.example.com"}); err != nil {
		t.Error(err)
	}
}

func TestLoadGoogleExtensions(t *testing.T) {
	doc2 = &openapi2.T{Extensions: map[string]interface{}{
		"x-google-allow":    `"all"`,
		"x-google-api-name": `"my-api"`,
	}}
	if err := loadGoogleExtensions(); err != nil {
		t.Fatal(err)
	}
	doc2 = &openapi2.T{Extensions: map[string]interface{}{
		"x-google-backend": map[string]interface{}{"address": "https://b.example.com"},
	}}
	if err := loadGoogleExtensions(); err != nil {
		t.Fatal(err)
	}
	doc2 = &openapi2.T{Extensions: map[string]interface{}{
		"x-google-backend": "bad",
	}}
	if err := loadGoogleExtensions(); err == nil {
		t.Error("expected error for bad backend")
	}
	doc2 = &openapi2.T{Extensions: map[string]interface{}{
		"x-google-management": "bad",
	}}
	if err := loadGoogleExtensions(); err == nil {
		t.Error("expected error for bad management")
	}
	doc2 = &openapi2.T{Extensions: map[string]interface{}{
		"x-google-api-name": `""`,
	}}
	if err := loadGoogleExtensions(); err == nil {
		t.Error("expected error for empty api name")
	}
	doc2 = &openapi2.T{Extensions: map[string]interface{}{
		"x-google-allow": `"bogus"`,
	}}
	if err := loadGoogleExtensions(); err == nil {
		t.Error("expected error for invalid allow value")
	}
	doc2 = nil
}

func TestLoadSwaggerFromFile(t *testing.T) {
	swagger := `swagger: "2.0"
info:
  title: t
  version: "1"
host: api.example.com
basePath: /v1
schemes: [https]
paths:
  /pets:
    get:
      operationId: listPets
      responses:
        "200":
          description: ok
`
	dir := writeTempFile(t, "swag.yaml", swagger)
	name, content, err := LoadSwaggerFromFile(filepath.Join(dir, "swag.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if name != "swag.yaml" || !strings.Contains(string(content), "listPets") {
		t.Errorf("unexpected result: %q %s", name, content)
	}

	jdir := writeTempFile(t, "swag.json", `{"swagger":"2.0","info":{"title":"t","version":"1"},"paths":{}}`)
	if _, _, err = LoadSwaggerFromFile(filepath.Join(jdir, "swag.json")); err != nil {
		t.Error(err)
	}

	if _, _, err = LoadSwaggerFromFile(filepath.Join(dir, "missing.yaml")); err == nil {
		t.Error("expected error for missing file")
	}
	bdir := writeTempFile(t, "bad.json", "{not json")
	if _, _, err = LoadSwaggerFromFile(filepath.Join(bdir, "bad.json")); err == nil {
		t.Error("expected error for bad json")
	}
	ydir := writeTempFile(t, "bad.yaml", "a: [unterminated")
	if _, _, err = LoadSwaggerFromFile(filepath.Join(ydir, "bad.yaml")); err == nil {
		t.Error("expected error for bad yaml")
	}
}

func TestGetSwaggerHTTPMethod(t *testing.T) {
	resetSecuritySchemes()
	item := openapi2.PathItem{
		Get:    &openapi2.Operation{OperationID: "g", Description: "d"},
		Post:   &openapi2.Operation{},
		Put:    &openapi2.Operation{},
		Patch:  &openapi2.Operation{},
		Delete: &openapi2.Operation{},
		Head:   &openapi2.Operation{},
	}
	m, err := getSwaggerHTTPMethod(item, "/pets")
	if err != nil {
		t.Fatal(err)
	}
	if m["get"].OperationID != "g" || m["get"].Description != "d" || m["get"].Verb != "GET" {
		t.Errorf("unexpected get detail: %+v", m["get"])
	}
	if m["post"].OperationID != "post_/pets" {
		t.Errorf("unexpected post operation id: %q", m["post"].OperationID)
	}
	if len(m) < 5 {
		t.Errorf("expected at least 5 methods, got %d", len(m))
	}
}

func TestGetHTTPMethodv2(t *testing.T) {
	dir := writeTempFile(t, "spec.yaml", testSpecV3)
	if _, err := LoadDocument(dir, "", "spec.yaml", false); err != nil {
		t.Fatal(err)
	}
	resetSecuritySchemes()
	seen := map[string]bool{}
	for first := docModel.Model.Paths.PathItems.First(); first != nil; first = first.Next() {
		m, err := getHTTPMethodv2(first.Value(), first.Key())
		if err != nil {
			t.Fatal(err)
		}
		for verb := range m {
			seen[verb] = true
		}
	}
	for _, v := range []string{"get", "post", "put", "patch", "delete", "options", "trace", "head"} {
		if !seen[v] {
			t.Errorf("missing verb %s", v)
		}
	}
}

func TestProcessPathExtensionsv2(t *testing.T) {
	spec := `openapi: 3.0.3
info: {title: t, version: "1"}
servers: [{url: "https://a.example.com/v1"}]
paths:
  /x:
    get:
      operationId: getX
      x-google-ratelimit:
        - name: rl
          identifier-ref: request.header.id
          rate-literal: 1ps
      x-google-quota:
        - name: ql
          allow-literal: "1"
          interval-literal: "1"
          timeunit-literal: minute
      responses:
        "200": {description: ok}
`
	dir := writeTempFile(t, "spec.yaml", spec)
	if _, err := LoadDocument(dir, "", "spec.yaml", false); err != nil {
		t.Fatal(err)
	}
	resetSecuritySchemes()
	item := docModel.Model.Paths.PathItems.First().Value()
	m, err := getHTTPMethodv2(item, "/x")
	if err != nil {
		t.Fatal(err)
	}
	d := m["get"]
	if len(d.SpikeArrest) != 1 || len(d.Quota) != 1 {
		t.Errorf("unexpected detail: %+v", d)
	}
	if err := GenerateAPIProxyDefFromOASv2("test", "d", "", "spec.yaml", true, false, TargetOptions{}); err != nil {
		t.Fatal(err)
	}
}
