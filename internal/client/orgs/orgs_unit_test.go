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

package orgs

import (
	"encoding/json"
	"internal/client/clienttest"
	"io"
	"net/http"
	"strings"
	"testing"
)

func unitServeOrgs(t *testing.T, wantPath string, code int, body string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != wantPath {
			t.Errorf("path = %s, want %s", r.URL.Path, wantPath)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	})
	clienttest.SetupMockClient(t, mux)
}

// Get is the client function that fetches a single org (GetOrg).
func TestUnitGetOrg(t *testing.T) {
	unitServeOrgs(t, "/v1/organizations/test-org", http.StatusOK,
		`{"name":"test-org","projectId":"test-project","runtimeType":"CLOUD"}`)

	resp, err := Get()
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), `"name":"test-org"`) {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetOrgError(t *testing.T) {
	unitServeOrgs(t, "/v1/organizations/test-org", http.StatusNotFound,
		`{"error":{"code":404,"message":"not found"}}`)

	if _, err := Get(); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitList(t *testing.T) {
	unitServeOrgs(t, "/v1/organizations/", http.StatusOK,
		`{"organizations":[{"organization":"test-org"}]}`)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), `"organization":"test-org"`) {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListError(t *testing.T) {
	unitServeOrgs(t, "/v1/organizations/", http.StatusForbidden,
		`{"error":{"code":403,"message":"denied"}}`)

	if _, err := List(); err == nil {
		t.Fatal("expected error on 403, got nil")
	}
}

const orgPath = "/v1/organizations/test-org"

type recorded struct {
	method string
	path   string
	query  string
	body   string
}

func recordingServer(t *testing.T, status int, resp string) *[]recorded {
	t.Helper()
	reqs := &[]recorded{}
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*reqs = append(*reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		w.WriteHeader(status)
		_, _ = w.Write([]byte(resp))
	}))
	return reqs
}

func expectReq(t *testing.T, reqs *[]recorded, idx int, method, path string) recorded {
	t.Helper()
	if len(*reqs) <= idx {
		t.Fatalf("got %d requests, want at least %d", len(*reqs), idx+1)
	}
	r := (*reqs)[idx]
	if r.method != method {
		t.Errorf("request %d method = %s, want %s", idx, r.method, method)
	}
	if r.path != path {
		t.Errorf("request %d path = %s, want %s", idx, r.path, path)
	}
	return r
}

func TestUnitValidRegion(t *testing.T) {
	if !validRegion("us-central1") {
		t.Error("us-central1 should be valid")
	}
	if validRegion("mars-north1") {
		t.Error("mars-north1 should be invalid")
	}
}

func TestUnitCreateOrg(t *testing.T) {
	reqs := recordingServer(t, 200, `{"name":"operations/1"}`)
	_, err := Create("desc", "us-central1", "net", false, "CLOUD", "PAYG", "key", true, "ckey", "cpkey", "loc")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, "/v1/organizations")
	if r.query != "parent=projects%2Ftest-project" {
		t.Errorf("query = %q", r.query)
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatalf("bad body %q: %v", r.body, err)
	}
	want := map[string]interface{}{
		"name": "test-org", "analyticsRegion": "us-central1", "runtimeType": "CLOUD",
		"description": "desc", "portalDisabled": true, "disableVpcPeering": false,
		"authorizedNetwork": "net", "runtimeDatabaseEncryptionKeyName": "key",
		"apiConsumerDataEncryptionKeyName": "ckey", "controlPlaneEncryptionKeyName": "cpkey",
		"apiConsumerDataLocation": "loc", "billingType": "PAYG",
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("body[%s] = %v, want %v", k, m[k], v)
		}
	}
}

func TestUnitCreateOrgDisableVpcPeering(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := Create("", "us-central1", "", true, "CLOUD", "", "key", false, "", "", ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := (*reqs)[0]
	var m map[string]any
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatalf("body is not valid JSON: %v: %s", err, r.body)
	}
	if m["disableVpcPeering"] != true {
		t.Errorf("body = %s", r.body)
	}
}

func TestUnitCreateOrgHybrid(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := Create("", "us-central1", "", false, "HYBRID", "", "", false, "", "", ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	if strings.Contains((*reqs)[0].body, "disableVpcPeering") {
		t.Errorf("hybrid body should not contain VPC fields: %s", (*reqs)[0].body)
	}
}

func TestUnitCreateOrgInvalid(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := Create("", "bad-region", "net", false, "CLOUD", "", "", false, "", "", ""); err == nil {
		t.Error("expected invalid region error")
	}
	if _, err := Create("", "us-central1", "", false, "CLOUD", "", "", false, "", "", ""); err == nil {
		t.Error("expected authorizedNetwork error")
	}
	if len(*reqs) != 0 {
		t.Errorf("expected no requests, got %d", len(*reqs))
	}
}

func TestUnitDeleteOrg(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := Delete(""); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodDelete, orgPath)
	if r.query != "" {
		t.Errorf("query = %q", r.query)
	}
	if _, err := Delete("MINIMUM"); err != nil {
		t.Fatalf("error: %v", err)
	}
	r = expectReq(t, reqs, 1, http.MethodDelete, orgPath)
	if r.query != "retention=MINIMUM" {
		t.Errorf("query = %q", r.query)
	}
}

func TestUnitDeleteOrgError(t *testing.T) {
	recordingServer(t, 403, `{"error":{"code":403}}`)
	if _, err := Delete(""); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitGetOrgField(t *testing.T) {
	recordingServer(t, 200, `{"name":"test-org","runtimeType":"CLOUD","projectId":"p1"}`)
	v, err := GetOrgField("runtimeType")
	if err != nil || v != "CLOUD" {
		t.Errorf("got %q, %v", v, err)
	}
	v, err = GetOrgField("projectId")
	if err != nil || v != "p1" {
		t.Errorf("got %q, %v", v, err)
	}
}

func TestUnitGetOrgFieldErrors(t *testing.T) {
	recordingServer(t, 500, `{}`)
	if _, err := GetOrgField("x"); err == nil {
		t.Error("expected HTTP error")
	}
	recordingServer(t, 200, `not json`)
	if _, err := GetOrgField("x"); err == nil {
		t.Error("expected JSON error")
	}
}

func TestUnitGetAddOn(t *testing.T) {
	recordingServer(t, 200, `{"addonsConfig":{
		"advancedApiOpsConfig":{"enabled":true},
		"monetizationConfig":{"enabled":true},
		"analyticsConfig":{"enabled":true}}}`)
	cases := map[string]bool{
		"advancedApiOpsConfig":     true,
		"integrationConfig":        false,
		"monetizationConfig":       true,
		"apiSecurityConfig":        false,
		"connectorsPlatformConfig": false,
		"analyticsConfig":          true,
		"unknown":                  false,
	}
	for name, want := range cases {
		if got := GetAddOn(name); got != want {
			t.Errorf("GetAddOn(%s) = %v, want %v", name, got, want)
		}
	}
}

func TestUnitGetAddOnErrors(t *testing.T) {
	recordingServer(t, 500, `{}`)
	if GetAddOn("analyticsConfig") {
		t.Error("expected false on HTTP error")
	}
	recordingServer(t, 200, `not json`)
	if GetAddOn("analyticsConfig") {
		t.Error("expected false on bad JSON")
	}
}

func TestUnitListOrgsRequest(t *testing.T) {
	reqs := recordingServer(t, 200, `{"organizations":[]}`)
	if _, err := List(); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(*reqs) != 1 || (*reqs)[0].method != http.MethodGet {
		t.Errorf("unexpected requests: %+v", *reqs)
	}
}

func TestUnitGetDeployedIngressConfig(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := GetDeployedIngressConfig(false); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodGet, orgPath+"/deployedIngressConfig")
	if r.query != "" {
		t.Errorf("query = %q", r.query)
	}
	if _, err := GetDeployedIngressConfig(true); err != nil {
		t.Fatalf("error: %v", err)
	}
	r = expectReq(t, reqs, 1, http.MethodGet, orgPath+"/deployedIngressConfig")
	if r.query != "view=full" {
		t.Errorf("query = %q", r.query)
	}
}

func TestUnitGetDeployments(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := GetDeployments(false); err != nil {
		t.Fatalf("error: %v", err)
	}
	if r := expectReq(t, reqs, 0, http.MethodGet, orgPath+"/deployments"); r.query != "" {
		t.Errorf("query = %q", r.query)
	}
	if _, err := GetDeployments(true); err != nil {
		t.Fatalf("error: %v", err)
	}
	if r := expectReq(t, reqs, 1, http.MethodGet, orgPath+"/deployments"); r.query != "sharedFlows=true" {
		t.Errorf("query = %q", r.query)
	}
}

func TestUnitGetAllDeployments(t *testing.T) {
	reqs := recordingServer(t, 200, `{"deployments":[]}`)
	resp, err := GetAllDeployments()
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(*reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(*reqs))
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad JSON %s: %v", resp, err)
	}
	if _, ok := out["proxies"]; !ok {
		t.Error("missing proxies")
	}
	if _, ok := out["sharedFlows"]; !ok {
		t.Error("missing sharedFlows")
	}
}

func TestUnitGetAllDeploymentsError(t *testing.T) {
	recordingServer(t, 500, `{}`)
	if _, err := GetAllDeployments(); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitSetOrgPropertyNew(t *testing.T) {
	var reqs []recorded
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		reqs = append(reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		_, _ = w.Write([]byte(`{"name":"test-org","properties":{"property":[{"name":"a","value":"1"}]}}`))
	}))
	if err := SetOrgProperty("b", "2"); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(reqs) != 2 || reqs[0].method != http.MethodGet || reqs[1].method != http.MethodPut {
		t.Fatalf("unexpected requests: %+v", reqs)
	}
	var o organization
	if err := json.Unmarshal([]byte(reqs[1].body), &o); err != nil {
		t.Fatalf("bad body: %v", err)
	}
	if len(o.Properties.Property) != 2 || o.Properties.Property[1].Name != "b" || o.Properties.Property[1].Value != "2" {
		t.Errorf("properties = %+v", o.Properties)
	}
}

func TestUnitSetOrgPropertyExisting(t *testing.T) {
	var put string
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			put = string(b)
		}
		_, _ = w.Write([]byte(`{"name":"test-org","properties":{"property":[{"name":"a","value":"1"}]}}`))
	}))
	if err := SetOrgProperty("a", "9"); err != nil {
		t.Fatalf("error: %v", err)
	}
	var o organization
	if err := json.Unmarshal([]byte(put), &o); err != nil {
		t.Fatalf("bad body %q: %v", put, err)
	}
	if len(o.Properties.Property) != 1 || o.Properties.Property[0].Value != "9" {
		t.Errorf("properties = %+v", o.Properties)
	}
}

func TestUnitSetOrgPropertyErrors(t *testing.T) {
	recordingServer(t, 500, `{}`)
	if err := SetOrgProperty("a", "1"); err == nil {
		t.Error("expected HTTP error")
	}
	recordingServer(t, 200, `not json`)
	if err := SetOrgProperty("a", "1"); err == nil {
		t.Error("expected JSON error")
	}
}

func TestUnitUpdateOrg(t *testing.T) {
	var reqs []recorded
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		reqs = append(reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		_, _ = w.Write([]byte(`{"name":"test-org","description":"old","authorizedNetwork":"oldnet"}`))
	}))
	if _, err := Update("new desc", "newnet"); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(reqs) != 2 || reqs[1].method != http.MethodPut || reqs[1].path != orgPath {
		t.Fatalf("unexpected requests: %+v", reqs)
	}
	var o organization
	if err := json.Unmarshal([]byte(reqs[1].body), &o); err != nil {
		t.Fatal(err)
	}
	if o.Description != "new desc" || o.AuthorizedNetwork != "newnet" {
		t.Errorf("org = %+v", o)
	}
}

func TestUnitUpdateOrgKeepsExisting(t *testing.T) {
	var put string
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			put = string(b)
		}
		_, _ = w.Write([]byte(`{"name":"test-org","description":"old","authorizedNetwork":"oldnet"}`))
	}))
	if _, err := Update("", ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(put, `"description":"old"`) || !strings.Contains(put, `"authorizedNetwork":"oldnet"`) {
		t.Errorf("body = %s", put)
	}
}

func TestUnitUpdateOrgErrors(t *testing.T) {
	recordingServer(t, 500, `{}`)
	if _, err := Update("d", ""); err == nil {
		t.Error("expected HTTP error")
	}
	recordingServer(t, 200, `not json`)
	if _, err := Update("d", ""); err == nil {
		t.Error("expected JSON error")
	}
}

func TestUnitSetAddons(t *testing.T) {
	var reqs []recorded
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		reqs = append(reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		_, _ = w.Write([]byte(`{"name":"test-org","addonsConfig":{"integrationConfig":{"enabled":true}}}`))
	}))
	if _, err := SetAddons(true, false, true, true, true, true); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(reqs))
	}
	r := reqs[1]
	if r.method != http.MethodPost || r.path != orgPath+":setAddons" {
		t.Errorf("request = %s %s", r.method, r.path)
	}
	for _, want := range []string{"advancedApiOpsConfig", "integrationConfig", "monetizationConfig",
		"connectorsPlatformConfig", "apiSecurityConfig", "analyticsConfig"} {
		if !strings.Contains(r.body, want) {
			t.Errorf("body missing %s: %s", want, r.body)
		}
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Errorf("body not valid JSON: %v", err)
	}
}

func TestUnitSetAddonsNoneEnabled(t *testing.T) {
	recordingServer(t, 200, `{"name":"test-org"}`)
	if _, err := SetAddons(false, false, false, false, false, false); err == nil {
		t.Fatal("expected error when no addon is enabled")
	}
}

func TestUnitSetAddonsErrors(t *testing.T) {
	recordingServer(t, 500, `{}`)
	if _, err := SetAddons(true, false, false, false, false, false); err == nil {
		t.Error("expected HTTP error")
	}
	recordingServer(t, 200, `not json`)
	if _, err := SetAddons(true, false, false, false, false, false); err == nil {
		t.Error("expected JSON error")
	}
}
