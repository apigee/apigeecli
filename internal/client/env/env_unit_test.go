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

package env

import (
	"encoding/json"
	"internal/client/clienttest"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const envBasePath = "/v1/organizations/test-org/environments"

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(envBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != envBasePath+"/test-env" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"test-env","state":"ACTIVE"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get(false)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if out["name"] != "test-env" || out["state"] != "ACTIVE" {
		t.Errorf("unexpected response: %v", out)
	}
}

func TestUnitGetDeployedConfig(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(envBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != envBasePath+"/test-env/deployedConfig" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"test-env/deployedConfig"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get(true)
	if err != nil {
		t.Fatalf("Get(true) returned error: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if out["name"] != "test-env/deployedConfig" {
		t.Errorf("unexpected response: %v", out)
	}
}

func TestUnitGetNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(envBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get(false); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(envBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`["dev","test","prod"]`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	var out []string
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if len(out) != 3 || out[0] != "dev" || out[2] != "prod" {
		t.Errorf("unexpected response: %v", out)
	}
}

func TestUnitListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(envBasePath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(); err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}

// recorded captures a single request seen by the mock server.
type recorded struct {
	method string
	path   string
	query  string
	body   string
}

// recordingServer sets up a mock client whose handler records every request
// and replies with the given status and body.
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

func TestUnitCreate(t *testing.T) {
	reqs := recordingServer(t, 200, `{"name":"test-env"}`)
	if _, err := Create("INTERMEDIATE", "PROXY", "http://proxy"); err != nil {
		t.Fatalf("Create error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, envBasePath)
	var m map[string]string
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatalf("bad body %q: %v", r.body, err)
	}
	if m["name"] != "test-env" || m["deployment_type"] != "PROXY" ||
		m["type"] != "INTERMEDIATE" || m["forwardProxyUri"] != "http://proxy" {
		t.Errorf("unexpected body: %v", m)
	}
}

func TestUnitCreateMinimal(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := Create("", "", ""); err != nil {
		t.Fatalf("Create error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, envBasePath)
	if r.body != `{"name":"test-env"}` {
		t.Errorf("body = %s", r.body)
	}
}

func TestUnitCreateInvalidDeploymentType(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := Create("", "BOGUS", ""); err == nil {
		t.Fatal("expected error for invalid deployment type")
	}
	if len(*reqs) != 0 {
		t.Errorf("expected no requests, got %d", len(*reqs))
	}
}

func TestUnitCreateError(t *testing.T) {
	recordingServer(t, 409, `{"error":{"code":409,"message":"exists"}}`)
	if _, err := Create("", "ARCHIVE", ""); err == nil {
		t.Fatal("expected error on 409")
	}
}

func TestUnitDelete(t *testing.T) {
	reqs := recordingServer(t, 200, `{"name":"test-env"}`)
	if _, err := Delete(); err != nil {
		t.Fatalf("Delete error: %v", err)
	}
	expectReq(t, reqs, 0, http.MethodDelete, envBasePath+"/test-env")
}

func TestUnitDeleteError(t *testing.T) {
	recordingServer(t, 404, `{"error":{"code":404}}`)
	if _, err := Delete(); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitGetDeployments(t *testing.T) {
	reqs := recordingServer(t, 200, `{"deployments":[]}`)
	if _, err := GetDeployments(false); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodGet, envBasePath+"/test-env/deployments")
	if r.query != "" {
		t.Errorf("query = %q, want empty", r.query)
	}
}

func TestUnitGetDeploymentsSharedFlows(t *testing.T) {
	reqs := recordingServer(t, 200, `{"deployments":[]}`)
	if _, err := GetDeployments(true); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodGet, envBasePath+"/test-env/deployments")
	if r.query != "sharedFlows=true" {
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
	if (*reqs)[1].query != "sharedFlows=true" {
		t.Errorf("second query = %q", (*reqs)[1].query)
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
	recordingServer(t, 500, `{"error":{"code":500}}`)
	if _, err := GetAllDeployments(); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitGetDeployedConfigFunc(t *testing.T) {
	reqs := recordingServer(t, 200, `{"name":"cfg"}`)
	resp, err := GetDeployedConfig()
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	expectReq(t, reqs, 0, http.MethodGet, envBasePath+"/test-env/deployedConfig")
	if string(resp) != `{"name":"cfg"}` {
		t.Errorf("resp = %s", resp)
	}
}

func TestUnitSetEnvPropertyNew(t *testing.T) {
	var reqs []recorded
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		reqs = append(reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		_, _ = w.Write([]byte(`{"name":"test-env","properties":{"property":[{"name":"a","value":"1"}]}}`))
	}))
	if err := SetEnvProperty("b", "2"); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(reqs))
	}
	if reqs[0].method != http.MethodGet || reqs[1].method != http.MethodPut {
		t.Errorf("methods = %s, %s", reqs[0].method, reqs[1].method)
	}
	var e Environment
	if err := json.Unmarshal([]byte(reqs[1].body), &e); err != nil {
		t.Fatalf("bad body: %v", err)
	}
	if len(e.Properties.Property) != 2 || e.Properties.Property[1].Name != "b" || e.Properties.Property[1].Value != "2" {
		t.Errorf("properties = %+v", e.Properties)
	}
}

func TestUnitSetEnvPropertyExisting(t *testing.T) {
	var put string
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			put = string(b)
		}
		_, _ = w.Write([]byte(`{"name":"test-env","properties":{"property":[{"name":"a","value":"1"}]}}`))
	}))
	if err := SetEnvProperty("a", "9"); err != nil {
		t.Fatalf("error: %v", err)
	}
	var e Environment
	if err := json.Unmarshal([]byte(put), &e); err != nil {
		t.Fatalf("bad body %q: %v", put, err)
	}
	if len(e.Properties.Property) != 1 || e.Properties.Property[0].Value != "9" {
		t.Errorf("properties = %+v", e.Properties)
	}
}

func TestUnitSetEnvPropertyGetError(t *testing.T) {
	recordingServer(t, 500, `{"error":{"code":500}}`)
	if err := SetEnvProperty("a", "1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitSetEnvPropertyBadJSON(t *testing.T) {
	recordingServer(t, 200, `not json`)
	if err := SetEnvProperty("a", "1"); err == nil {
		t.Fatal("expected JSON error")
	}
}

func TestUnitClearEnvProperties(t *testing.T) {
	var reqs []recorded
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		reqs = append(reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		_, _ = w.Write([]byte(`{"name":"test-env","description":"d","properties":{"property":[{"name":"a","value":"1"}]}}`))
	}))
	if err := ClearEnvProperties(); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(reqs) != 2 || reqs[1].method != http.MethodPut {
		t.Fatalf("unexpected requests: %+v", reqs)
	}
	if strings.Contains(reqs[1].body, "properties") {
		t.Errorf("body still has properties: %s", reqs[1].body)
	}
	if !strings.Contains(reqs[1].body, `"description":"d"`) {
		t.Errorf("body lost description: %s", reqs[1].body)
	}
}

func TestUnitClearEnvPropertiesError(t *testing.T) {
	recordingServer(t, 500, `{}`)
	if err := ClearEnvProperties(); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitSecurityActionsConfig(t *testing.T) {
	reqs := recordingServer(t, 200, `{"enabled":true}`)
	if _, err := GetSecurityActionsConfig(); err != nil {
		t.Fatalf("error: %v", err)
	}
	expectReq(t, reqs, 0, http.MethodGet, envBasePath+"/test-env/securityActionsConfig")
}

func TestUnitGetSecurityRuntimeConfig(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := GetSecurityRuntimeConfig(); err != nil {
		t.Fatalf("error: %v", err)
	}
	expectReq(t, reqs, 0, http.MethodGet, envBasePath+"/test-env/apiSecurityRuntimeConfig")
}

func TestUnitUpdateSecurityActionsConfig(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := UpdateSecurityActionsConfig(true); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPatch, envBasePath+"/test-env/apiSecurityRuntimeConfig")
	var m map[string]any
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatalf("body is not valid JSON: %v: %s", err, r.body)
	}
	if m["payload"] != true ||
		m["name"] != "organizations/test-org/environments/test-env/securityActionsConfig" {
		t.Errorf("body = %s", r.body)
	}
}

func TestUnitExport(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(envBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`["dev","prod"]`))
	})
	mux.HandleFunc(envBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, envBasePath+"/")
		_, _ = w.Write([]byte(`{"name":"` + name + `","type":"BASE"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Export()
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	list, err := MarshalEnvironmentList(resp)
	if err != nil {
		t.Fatalf("bad export JSON: %v", err)
	}
	if len(list.Environment) != 2 || list.Environment[0].Name != "dev" || list.Environment[1].Name != "prod" {
		t.Errorf("unexpected export: %+v", list)
	}
}

func TestUnitExportListError(t *testing.T) {
	recordingServer(t, 500, `{}`)
	if _, err := Export(); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitImport(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	dir := t.TempDir()
	f := filepath.Join(dir, "envs.json")
	content := `{"environment":[{"name":"e1","type":"BASE"},{"name":"e2","deploymentType":"PROXY"}]}`
	if err := os.WriteFile(f, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(f); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(*reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(*reqs))
	}
	if !strings.Contains((*reqs)[0].body, `"name":"e1"`) || !strings.Contains((*reqs)[1].body, `"name":"e2"`) {
		t.Errorf("bodies: %q %q", (*reqs)[0].body, (*reqs)[1].body)
	}
}

func TestUnitImportErrors(t *testing.T) {
	recordingServer(t, 500, `{}`)
	if err := Import(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("expected error for missing file")
	}
	f := filepath.Join(t.TempDir(), "envs.json")
	if err := os.WriteFile(f, []byte(`{"environment":[{"name":"e1"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(f); err == nil {
		t.Error("expected error from failing create")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`nope`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(bad); err == nil {
		t.Error("expected error for bad JSON")
	}
}

func TestUnitMarshalEnvironmentListError(t *testing.T) {
	if _, err := MarshalEnvironmentList([]byte("x")); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitGetAddonsConfig(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := GetAddonsConfig(""); err != nil {
		t.Fatalf("error: %v", err)
	}
	if _, err := GetAddonsConfig("other"); err != nil {
		t.Fatalf("error: %v", err)
	}
	expectReq(t, reqs, 0, http.MethodGet, envBasePath+"/test-env/addonsConfig")
	expectReq(t, reqs, 1, http.MethodGet, envBasePath+"/other/addonsConfig")
}

func TestUnitIsAnalyticsEnabled(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(envBasePath+"/base", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"name":"base","type":"BASE"}`))
	})
	mux.HandleFunc(envBasePath+"/bad", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`nope`))
	})
	mux.HandleFunc(envBasePath+"/missing", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
	})
	clienttest.SetupMockClient(t, mux)

	enabled, err := IsAnalyticsEnabled("base")
	if err != nil || enabled {
		t.Errorf("base: enabled=%v err=%v", enabled, err)
	}
	if _, err := IsAnalyticsEnabled("bad"); err == nil {
		t.Error("expected JSON error")
	}
	if _, err := IsAnalyticsEnabled("missing"); err == nil {
		t.Error("expected HTTP error")
	}
}

func TestUnitIAM(t *testing.T) {
	reqs := recordingServer(t, 200, `{"etag":"x"}`)
	if _, err := GetIAM(); err != nil {
		t.Fatalf("GetIAM error: %v", err)
	}
	expectReq(t, reqs, 0, http.MethodGet, envBasePath+"/test-env:getIamPolicy")

	if _, err := TestIAM("proxies", "create"); err != nil {
		t.Fatalf("TestIAM error: %v", err)
	}
	r := expectReq(t, reqs, 1, http.MethodPost, envBasePath+"/test-env:testIamPermissions")
	if !strings.Contains(r.body, "apigee.proxies.create") {
		t.Errorf("body = %s", r.body)
	}
}

func TestUnitIAMInvalidMemberType(t *testing.T) {
	recordingServer(t, 200, `{}`)
	if err := SetIAM("a@b.com", "roles/viewer", "bogus"); err == nil {
		t.Error("SetIAM: expected error")
	}
	if err := RemoveIAM("bogus:a@b.com", "roles/viewer"); err == nil {
		t.Error("RemoveIAM: expected error")
	}
}

func TestUnitIsValidMemberType(t *testing.T) {
	for _, m := range []string{"serviceAccount", "group", "user", "domain"} {
		if !isValidMemberType(m) {
			t.Errorf("%s should be valid", m)
		}
	}
	if isValidMemberType("nope") {
		t.Error("nope should be invalid")
	}
}

func TestUnitDebugMask(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := GetDebug(); err != nil {
		t.Fatalf("GetDebug error: %v", err)
	}
	expectReq(t, reqs, 0, http.MethodGet, envBasePath+"/test-env/debugmask")
	if _, err := SetDebug([]byte(`{"requestXPaths":["/a"]}`)); err != nil {
		t.Fatalf("SetDebug error: %v", err)
	}
	r := expectReq(t, reqs, 1, http.MethodPatch, envBasePath+"/test-env/debugmask")
	if !strings.Contains(r.body, "requestXPaths") {
		t.Errorf("body = %s", r.body)
	}
	if _, err := SetDebug([]byte("nope")); err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestUnitArchives(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := envBasePath + "/test-env/archiveDeployments"
	if _, err := GetArchive("a1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 0, http.MethodGet, base+"/a1")
	if _, err := ListArchives(); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 1, http.MethodGet, base)
	if _, err := DeleteArchive("a1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 2, http.MethodDelete, base+"/a1")
}

func TestUnitTraceConfig(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := envBasePath + "/test-env/traceConfig"
	if _, err := GetTraceConfig(); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 0, http.MethodGet, base)
	if _, err := UpdateTraceConfig("JAEGER", "host:1234", "PROBABILITY", "0.5"); err != nil {
		t.Fatal(err)
	}
	r := expectReq(t, reqs, 1, http.MethodPatch, base)
	if !strings.Contains(r.body, "JAEGER") || !strings.Contains(r.body, "host:1234") {
		t.Errorf("body = %s", r.body)
	}
	if _, err := ImportTraceConfig(`{"exporter":"CLOUD_TRACE"}`); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 2, http.MethodPatch, base)
}

func TestUnitUpdateTraceConfigInvalid(t *testing.T) {
	recordingServer(t, 200, `{}`)
	if _, err := UpdateTraceConfig("BAD", "", "OFF", ""); err == nil {
		t.Error("expected invalid exporter error")
	}
	if _, err := UpdateTraceConfig("JAEGER", "e", "BAD", ""); err == nil {
		t.Error("expected invalid sampler error")
	}
}

func TestUnitDisableTraceConfig(t *testing.T) {
	var reqs []recorded
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		reqs = append(reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		_, _ = w.Write([]byte(`{"exporter":"CLOUD_TRACE","samplingConfig":{"sampler":"PROBABILITY","samplingRate":0.5}}`))
	}))
	if _, err := DisableTraceConfig(); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(reqs) != 2 || reqs[1].method != http.MethodPatch {
		t.Fatalf("unexpected requests: %+v", reqs)
	}
	if !strings.Contains(reqs[1].body, `"OFF"`) {
		t.Errorf("body = %s", reqs[1].body)
	}
}

func TestUnitDisableTraceConfigNotConfigured(t *testing.T) {
	recordingServer(t, 200, `{}`)
	if _, err := DisableTraceConfig(); err == nil {
		t.Fatal("expected not-configured error")
	}
}

func TestUnitTraceOverrides(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := envBasePath + "/test-env/traceConfig/overrides"
	if _, err := CreateTraceOverrides("proxy1", "", "", "PROBABILITY", "0.1"); err != nil {
		t.Fatal(err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, base)
	if !strings.Contains(r.body, `"apiProxy":"proxy1"`) {
		t.Errorf("body = %s", r.body)
	}
	if _, err := GetTraceOverrides("o1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 1, http.MethodGet, base+"/o1")
	if _, err := ListTraceOverrides(); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 2, http.MethodGet, base)
	if _, err := DeleteTraceOverrides("o1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 3, http.MethodDelete, base+"/o1")
	if _, err := CreateTraceOverrides("p", "", "", "BAD", ""); err == nil {
		t.Error("expected invalid sampler error")
	}
}

func TestUnitSecurityActions(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := envBasePath + "/test-env/securityActions"
	if _, err := CreateSecurityAction("sa1", []byte(`{"description":"d"}`)); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 0, http.MethodPost, base)
	if _, err := DisableSecurityAction("sa1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 1, http.MethodPost, base+"/sa1:disable")
	if _, err := EnableSecurityAction("sa1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 2, http.MethodPost, base+"/sa1:enable")
	if _, err := GetSecurityAction("sa1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 3, http.MethodGet, base+"/sa1")
	if _, err := ListSecurityActions(10, "tok", "f"); err != nil {
		t.Fatal(err)
	}
	r := expectReq(t, reqs, 4, http.MethodGet, base)
	for _, want := range []string{"pageSize=10", "pageToken=tok", "filter=f"} {
		if !strings.Contains(r.query, want) {
			t.Errorf("query %q missing %s", r.query, want)
		}
	}
	if _, err := ListSecurityActions(-1, "", ""); err != nil {
		t.Fatal(err)
	}
	if r := expectReq(t, reqs, 5, http.MethodGet, base); r.query != "" {
		t.Errorf("query = %q", r.query)
	}
	if _, err := CreateSecurityAction("x", []byte("nope")); err == nil {
		t.Error("expected invalid JSON error")
	}
}

func TestUnitSecurityIncidents(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := envBasePath + "/test-env/securityIncidents"
	if _, err := GetSecurityIncident("i1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 0, http.MethodGet, base+"/i1")
	if _, err := ListSecurityIncidents(5, "tok", "f"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 1, http.MethodGet, base)
}
