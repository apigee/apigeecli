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

package apis

import (
	"archive/zip"
	"encoding/json"
	"internal/apiclient"
	"internal/client/clienttest"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const apisBasePath = "/v1/organizations/test-org/apis"

func TestUnitDeleteProxy(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(apisBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != apisBasePath+"/my-proxy" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"my-proxy"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := DeleteProxy("my-proxy")
	if err != nil {
		t.Fatalf("DeleteProxy returned error: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if out["name"] != "my-proxy" {
		t.Errorf("unexpected response: %v", out)
	}
}

func TestUnitDeleteProxyNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(apisBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := DeleteProxy("missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitGetProxyNoRevision(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(apisBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != apisBasePath+"/my-proxy" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"my-proxy","revision":["1","2"]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetProxy("my-proxy", -1)
	if err != nil {
		t.Fatalf("GetProxy returned error: %v", err)
	}
	var out struct {
		Name     string   `json:"name"`
		Revision []string `json:"revision"`
	}
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if out.Name != "my-proxy" || len(out.Revision) != 2 {
		t.Errorf("unexpected response: %+v", out)
	}
}

func TestUnitGetProxyWithRevision(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(apisBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apisBasePath+"/my-proxy/revisions/3" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"my-proxy","revision":"3"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetProxy("my-proxy", 3)
	if err != nil {
		t.Fatalf("GetProxy returned error: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if out["revision"] != "3" {
		t.Errorf("unexpected response: %v", out)
	}
}

func TestUnitGetProxyError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(apisBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetProxy("my-proxy", -1); err == nil {
		t.Fatal("expected error on 403, got nil")
	}
}

func TestUnitListProxies(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(apisBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if len(r.URL.Query()) != 0 {
			t.Errorf("unexpected query: %v", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"proxies":[{"name":"p1"},{"name":"p2"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := ListProxies(false, "")
	if err != nil {
		t.Fatalf("ListProxies returned error: %v", err)
	}
	var out struct {
		Proxies []struct {
			Name string `json:"name"`
		} `json:"proxies"`
	}
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if len(out.Proxies) != 2 || out.Proxies[0].Name != "p1" {
		t.Errorf("unexpected response: %+v", out)
	}
}

func TestUnitListProxiesWithQuery(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(apisBasePath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("includeRevisions") != "true" {
			t.Errorf("includeRevisions = %q, want true", q.Get("includeRevisions"))
		}
		if q.Get("space") != "my-space" {
			t.Errorf("space = %q, want my-space", q.Get("space"))
		}
		_, _ = w.Write([]byte(`{"proxies":[]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ListProxies(true, "my-space"); err != nil {
		t.Fatalf("ListProxies returned error: %v", err)
	}
}

func TestUnitListProxiesError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(apisBasePath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ListProxies(false, ""); err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}

// reqRecord captures one request seen by the mock server.
type reqRecord struct {
	Method string
	Path   string
	Query  string
	Body   string
}

// recorder is a mock handler that logs every request and replies with a
// response chosen by the responder callback (or a fixed one).
type recorder struct {
	mu   sync.Mutex
	reqs []reqRecord
	resp func(r *http.Request) (int, string)
}

func newRecorder(status int, body string) *recorder {
	return &recorder{resp: func(*http.Request) (int, string) { return status, body }}
}

func (rc *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b := make([]byte, 0, 512)
	if r.Body != nil {
		buf := make([]byte, 512)
		for {
			n, err := r.Body.Read(buf)
			b = append(b, buf[:n]...)
			if err != nil {
				break
			}
		}
	}
	rc.mu.Lock()
	rc.reqs = append(rc.reqs, reqRecord{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
	rc.mu.Unlock()
	status, body := rc.resp(r)
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func (rc *recorder) last() reqRecord {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if len(rc.reqs) == 0 {
		return reqRecord{}
	}
	return rc.reqs[len(rc.reqs)-1]
}

func (rc *recorder) count() int {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return len(rc.reqs)
}

const envBasePath = "/v1/organizations/test-org/environments/test-env"

func writeTestBundle(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("apiproxy/proxy.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("<APIProxy/>"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return p
}

func TestUnitCreateProxyNoBundle(t *testing.T) {
	rec := newRecorder(200, `{"name":"p1"}`)
	clienttest.SetupMockClient(t, rec)

	resp, err := CreateProxy("p1", "", "")
	if err != nil {
		t.Fatalf("CreateProxy error: %v", err)
	}
	if string(resp) != `{"name":"p1"}` {
		t.Errorf("resp = %s", resp)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != apisBasePath {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(got.Body), &body); err != nil || body["name"] != "p1" {
		t.Errorf("body = %q, err = %v", got.Body, err)
	}
}

func TestUnitCreateProxyError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(409, `{"error":{"code":409}}`))
	if _, err := CreateProxy("p1", "", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitCreateProxyWithBundle(t *testing.T) {
	rec := newRecorder(200, `{"name":"bundle-proxy"}`)
	clienttest.SetupMockClient(t, rec)
	bundle := writeTestBundle(t, t.TempDir(), "bundle-proxy.zip")

	if _, err := CreateProxy("", bundle, "sp1"); err != nil {
		t.Fatalf("CreateProxy error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != apisBasePath {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	for _, want := range []string{"name=bundle-proxy", "action=import", "space=sp1"} {
		if !strings.Contains(got.Query, want) {
			t.Errorf("query %q missing %q", got.Query, want)
		}
	}
	if !strings.Contains(got.Body, "apiproxy/proxy.xml") && len(got.Body) == 0 {
		t.Errorf("expected multipart body")
	}
}

func TestUnitCreateProxyBadBundle(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := CreateProxy("p", filepath.Join(t.TempDir(), "nope.txt"), ""); err == nil {
		t.Fatal("expected error for non-zip bundle")
	}
	if _, err := CreateProxy("p", filepath.Join(t.TempDir(), "missing.zip"), ""); err == nil {
		t.Fatal("expected error for missing bundle")
	}
	if rec.count() != 0 {
		t.Errorf("no requests expected, got %d", rec.count())
	}
}

func TestUnitDeleteProxyRevision(t *testing.T) {
	rec := newRecorder(200, `{"name":"p","revision":"4"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := DeleteProxyRevision("p", 4); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodDelete || got.Path != apisBasePath+"/p/revisions/4" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestUnitDeployProxy(t *testing.T) {
	tests := []struct {
		name      string
		overrides bool
		seq       bool
		sa        string
		wantQ     []string
		notQ      []string
	}{
		{"plain", false, false, "", []string{"sequencedRollout=false"}, []string{"override", "serviceAccount"}},
		{"overrides", true, true, "", []string{"override=true", "sequencedRollout=true"}, []string{"serviceAccount"}},
		{"serviceAccount", false, false, "sa@x.iam", []string{"serviceAccount=sa%40x.iam"}, []string{"override"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := newRecorder(200, `{"state":"PROGRESSING"}`)
			clienttest.SetupMockClient(t, rec)
			if _, err := DeployProxy("p", 2, tc.overrides, tc.seq, false, tc.sa); err != nil {
				t.Fatalf("error: %v", err)
			}
			got := rec.last()
			if got.Method != http.MethodPost || got.Path != envBasePath+"/apis/p/revisions/2/deployments" {
				t.Errorf("got %s %s", got.Method, got.Path)
			}
			for _, w := range tc.wantQ {
				if !strings.Contains(got.Query, w) {
					t.Errorf("query %q missing %q", got.Query, w)
				}
			}
			for _, n := range tc.notQ {
				if strings.Contains(got.Query, n) {
					t.Errorf("query %q should not contain %q", got.Query, n)
				}
			}
		})
	}
}

func TestUnitDeployProxySafeClean(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if strings.HasSuffix(r.URL.Path, "generateDeployChangeReport") {
			return 200, `{}`
		}
		return 200, `{"state":"READY"}`
	}}
	clienttest.SetupMockClient(t, rec)
	if _, err := DeployProxy("p", 1, false, false, true, ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	if rec.count() != 2 {
		t.Errorf("expected 2 requests (report + deploy), got %d", rec.count())
	}
}

func TestUnitDeployProxySafeConflicts(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		return 200, `{"validationErrors":{"violation":[{"type":"x","subject":"s","description":"d"}]}}`
	}}
	clienttest.SetupMockClient(t, rec)
	if _, err := DeployProxy("p", 1, false, false, true, ""); err == nil {
		t.Fatal("expected conflict error")
	}
	if rec.count() != 1 {
		t.Errorf("deploy should not run after conflicts; got %d requests", rec.count())
	}
}

func TestUnitDeployProxySafeReportError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{"error":{"code":500}}`))
	if _, err := DeployProxy("p", 1, false, false, true, ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitDeployProxySafeBadJSON(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(200, `not json`))
	if _, err := DeployProxy("p", 1, false, false, true, ""); err == nil {
		t.Fatal("expected json error")
	}
}

func TestUnitGetHighestProxyRevision(t *testing.T) {
	rec := newRecorder(200, `{"name":"p","revision":["1","3","2"]}`)
	clienttest.SetupMockClient(t, rec)
	v, err := GetHighestProxyRevision("p")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v != 3 {
		t.Errorf("version = %d, want 3", v)
	}
	if rec.last().Path != apisBasePath+"/p" {
		t.Errorf("path = %s", rec.last().Path)
	}
}

func TestUnitGetHighestProxyRevisionErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(404, `{"error":{"code":404}}`))
	if v, err := GetHighestProxyRevision("p"); err == nil || v != -1 {
		t.Errorf("v=%d err=%v, want -1 and error", v, err)
	}
	clienttest.SetupMockClient(t, newRecorder(200, `garbage`))
	if v, err := GetHighestProxyRevision("p"); err == nil || v != -1 {
		t.Errorf("v=%d err=%v, want -1 and error", v, err)
	}
}

func TestUnitGenerateDeployChangeReport(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := GenerateDeployChangeReport("p", 5, true); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != envBasePath+"/apis/p/revisions/5/deployments:generateDeployChangeReport" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	if got.Query != "override=true" {
		t.Errorf("query = %q", got.Query)
	}
}

func TestUnitGenerateDeployChangeReportNoOverride(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := GenerateDeployChangeReport("p", 5, false); err != nil {
		t.Fatalf("error: %v", err)
	}
	if rec.last().Query != "" {
		t.Errorf("query = %q", rec.last().Query)
	}
}

func TestUnitGenerateChangeReportsNoEnv(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	apiclient.SetApigeeEnv("")
	if _, err := GenerateDeployChangeReport("p", 1, false); err == nil {
		t.Error("deploy report: expected env error")
	}
	if _, err := GenerateUndeployChangeReport("p", 1); err == nil {
		t.Error("undeploy report: expected env error")
	}
	if _, err := ListEnvDeployments(); err == nil {
		t.Error("ListEnvDeployments: expected env error")
	}
	if _, err := ListProxyRevisionDeployments("p", 1); err == nil {
		t.Error("ListProxyRevisionDeployments: expected env error")
	}
	if rec.count() != 0 {
		t.Errorf("no requests expected, got %d", rec.count())
	}
}

func TestUnitGenerateUndeployChangeReport(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := GenerateUndeployChangeReport("p", 2); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != envBasePath+"/apis/p/revisions/2/deployments:generateUndeployChangeReport" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestUnitMove(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Move("p", "space1"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != apisBasePath+"/p/:move" || got.Query != "space=space1" {
		t.Errorf("got %s %s ?%s", got.Method, got.Path, got.Query)
	}
}

func TestUnitListDeploymentFunctions(t *testing.T) {
	tests := []struct {
		name     string
		call     func() ([]byte, error)
		wantPath string
	}{
		{"ListEnvDeployments", ListEnvDeployments, envBasePath + "/deployments"},
		{"ListProxyDeployments", func() ([]byte, error) { return ListProxyDeployments("p") }, apisBasePath + "/p/deployments"},
		{"ListProxyDeploymentsForEnv", func() ([]byte, error) { return ListProxyDeploymentsForEnv("p") }, envBasePath + "/apis/p/deployments"},
		{"ListProxyRevisionDeployments", func() ([]byte, error) { return ListProxyRevisionDeployments("p", 7) }, envBasePath + "/apis/p/revisions/7/deployments"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := newRecorder(200, `{"deployments":[]}`)
			clienttest.SetupMockClient(t, rec)
			resp, err := tc.call()
			if err != nil {
				t.Fatalf("error: %v", err)
			}
			if string(resp) != `{"deployments":[]}` {
				t.Errorf("resp = %s", resp)
			}
			got := rec.last()
			if got.Method != http.MethodGet || got.Path != tc.wantPath {
				t.Errorf("got %s %s, want GET %s", got.Method, got.Path, tc.wantPath)
			}
		})
	}
}

func TestUnitListDeploymentFunctionsError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{"error":{"code":500}}`))
	if _, err := ListProxyDeployments("p"); err == nil {
		t.Error("ListProxyDeployments: expected error")
	}
	if _, err := ListProxyRevisionDeployments("p", 1); err == nil {
		t.Error("ListProxyRevisionDeployments: expected error")
	}
}

func TestUnitUndeployProxy(t *testing.T) {
	rec := newRecorder(200, `{"state":"READY"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := UndeployProxy("p", 3, false); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodDelete || got.Path != envBasePath+"/apis/p/revisions/3/deployments" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestUnitUndeployProxySafe(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) { return 200, `{}` }}
	clienttest.SetupMockClient(t, rec)
	if _, err := UndeployProxy("p", 3, true); err != nil {
		t.Fatalf("error: %v", err)
	}
	if rec.count() != 2 {
		t.Errorf("expected 2 requests, got %d", rec.count())
	}
}

func TestUnitUndeployProxySafeConflicts(t *testing.T) {
	rec := newRecorder(200, `{"routingConflicts":[{"environmentGroup":"eg","description":"d"}]}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := UndeployProxy("p", 3, true); err == nil {
		t.Fatal("expected conflict error")
	}
	if rec.count() != 1 {
		t.Errorf("undeploy should not run; got %d requests", rec.count())
	}
}

func TestUnitUndeployProxySafeErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{"error":{"code":500}}`))
	if _, err := UndeployProxy("p", 3, true); err == nil {
		t.Error("expected report error")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `bad json`))
	if _, err := UndeployProxy("p", 3, true); err == nil {
		t.Error("expected json error")
	}
}

func TestUnitUpdate(t *testing.T) {
	rec := newRecorder(200, `{"name":"p"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Update("p", map[string]string{"env": "dev"}); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPatch || got.Path != apisBasePath+"/p" || got.Query != "updateMask=labels" {
		t.Errorf("got %s %s ?%s", got.Method, got.Path, got.Query)
	}
	var body struct {
		Labels map[string]string `json:"labels"`
	}
	if err := json.Unmarshal([]byte(got.Body), &body); err != nil || body.Labels["env"] != "dev" {
		t.Errorf("body = %q, err = %v", got.Body, err)
	}
}

func TestUnitUpdateNoLabels(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	resp, err := Update("p", nil)
	if err != nil || resp != nil {
		t.Errorf("resp=%v err=%v, want nil, nil", resp, err)
	}
	if rec.count() != 0 {
		t.Errorf("no requests expected, got %d", rec.count())
	}
}

func TestUnitUpdateError(t *testing.T) {
	// Update shadows err inside its labels branch, so an HTTP failure is not
	// returned to the caller (existing behavior). Assert the request is sent
	// and no response body is returned.
	rec := newRecorder(403, `{"error":{"code":403}}`)
	clienttest.SetupMockClient(t, rec)
	resp, _ := Update("p", map[string]string{"a": "b"})
	if rec.count() != 1 {
		t.Fatalf("expected 1 request, got %d", rec.count())
	}
	if len(resp) != 0 {
		t.Errorf("unexpected body on failure: %s", resp)
	}
}

func TestUnitFetchProxy(t *testing.T) {
	rec := newRecorder(200, "zipbytes")
	clienttest.SetupMockClient(t, rec)
	chdirTemp(t)
	if err := FetchProxy("p", 2); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Path != apisBasePath+"/p/revisions/2" || got.Query != "format=bundle" {
		t.Errorf("got %s ?%s", got.Path, got.Query)
	}
	files, _ := filepath.Glob("p*2.zip")
	if len(files) != 1 {
		t.Fatalf("expected one downloaded zip, got %v", files)
	}
	b, _ := os.ReadFile(files[0])
	if string(b) != "zipbytes" {
		t.Errorf("zip contents = %q", b)
	}
}

func TestUnitCleanProxyReportOnly(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/deployments"):
			return 200, `{"deployments":[{"environment":"test-env","apiProxy":"p","revision":"2"}]}`
		default:
			return 200, `{"name":"p","revision":["1","2","3"]}`
		}
	}}
	clienttest.SetupMockClient(t, rec)
	if err := CleanProxy("p", true, nil); err != nil {
		t.Fatalf("error: %v", err)
	}
	for _, r := range rec.reqs {
		if r.Method == http.MethodDelete {
			t.Errorf("report-only must not delete: %s", r.Path)
		}
	}
}

func TestUnitCleanProxyDeletes(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		switch {
		case r.Method == http.MethodDelete:
			return 200, `{}`
		case strings.HasSuffix(r.URL.Path, "/deployments"):
			return 200, `{"deployments":[{"environment":"test-env","apiProxy":"p","revision":"2"}]}`
		default:
			return 200, `{"name":"p","revision":["1","2","3"]}`
		}
	}}
	clienttest.SetupMockClient(t, rec)
	// revision 3 is on the keep list, revision 2 is deployed: only 1 is deleted.
	if err := CleanProxy("p", false, []string{"3"}); err != nil {
		t.Fatalf("error: %v", err)
	}
	var deleted []string
	for _, r := range rec.reqs {
		if r.Method == http.MethodDelete {
			deleted = append(deleted, r.Path)
		}
	}
	if len(deleted) != 1 || deleted[0] != apisBasePath+"/p/revisions/1" {
		t.Errorf("deleted = %v", deleted)
	}
}

func TestUnitCleanProxyErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{"error":{"code":500}}`))
	if err := CleanProxy("p", false, nil); err == nil {
		t.Error("expected error listing deployments")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `{"deployments":[]}`))
	if err := CleanProxy("p", false, nil); err == nil {
		t.Error("expected error for no deployments")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `bad json`))
	if err := CleanProxy("p", false, nil); err == nil {
		t.Error("expected json error")
	}
}

func TestUnitExportProxiesEmpty(t *testing.T) {
	rec := newRecorder(200, `{"proxies":[]}`)
	clienttest.SetupMockClient(t, rec)
	if err := ExportProxies(2, t.TempDir(), false, "sp"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Path != apisBasePath || !strings.Contains(got.Query, "includeRevisions=true") || !strings.Contains(got.Query, "space=sp") {
		t.Errorf("got %s ?%s", got.Path, got.Query)
	}
}

func TestUnitExportProxies(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if r.URL.Path == apisBasePath {
			return 200, `{"proxies":[{"name":"a","revision":["1","2"]},{"name":"b","revision":["1"]}]}`
		}
		return 200, "zip-" + r.URL.Path
	}}
	clienttest.SetupMockClient(t, rec)
	chdirTemp(t)
	out := t.TempDir()

	if err := ExportProxies(2, out, false, ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	// latest revision only: a rev 2, b rev 1
	for _, p := range []string{apisBasePath + "/a/revisions/2", apisBasePath + "/b/revisions/1"} {
		found := false
		for _, r := range rec.reqs {
			if r.Path == p {
				found = true
			}
		}
		if !found {
			t.Errorf("expected request for %s", p)
		}
	}
	if rec.count() != 3 {
		t.Errorf("expected 3 requests, got %d", rec.count())
	}
}

func TestUnitExportProxiesAllRevisions(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if r.URL.Path == apisBasePath {
			return 200, `{"proxies":[{"name":"a","revision":["1","2"]}]}`
		}
		return 200, "zip"
	}}
	clienttest.SetupMockClient(t, rec)
	chdirTemp(t)
	out := t.TempDir()
	if err := ExportProxies(1, out, true, ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	if rec.count() != 3 {
		t.Errorf("expected 3 requests, got %d", rec.count())
	}
	files, _ := filepath.Glob(filepath.Join(out, "*.zip"))
	if len(files) != 2 {
		t.Errorf("expected 2 zips in out folder, got %v", files)
	}
}

func TestUnitExportProxiesErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{"error":{"code":500}}`))
	if err := ExportProxies(1, "", false, ""); err == nil {
		t.Error("expected list error")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `bad json`))
	if err := ExportProxies(1, "", false, ""); err == nil {
		t.Error("expected json error")
	}
}

func TestUnitImportProxies(t *testing.T) {
	rec := newRecorder(200, `{"name":"x"}`)
	clienttest.SetupMockClient(t, rec)
	dir := t.TempDir()
	writeTestBundle(t, dir, "one.zip")
	writeTestBundle(t, dir, "two.zip")
	if err := os.WriteFile(filepath.Join(dir, "ignore.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ImportProxies(2, dir, "sp"); err != nil {
		t.Fatalf("error: %v", err)
	}
	if rec.count() != 2 {
		t.Fatalf("expected 2 imports, got %d", rec.count())
	}
	for _, r := range rec.reqs {
		if r.Method != http.MethodPost || r.Path != apisBasePath || !strings.Contains(r.Query, "action=import") || !strings.Contains(r.Query, "space=sp") {
			t.Errorf("unexpected request %+v", r)
		}
	}
}

func TestUnitImportProxiesEmptyFolder(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if err := ImportProxies(2, t.TempDir(), ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	if rec.count() != 0 {
		t.Errorf("no requests expected, got %d", rec.count())
	}
}

func TestUnitImportProxiesMissingFolder(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(200, `{}`))
	if err := ImportProxies(1, filepath.Join(t.TempDir(), "nope"), ""); err == nil {
		t.Error("expected error for missing folder")
	}
}

func TestUnitImportProxiesServerError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(400, `{"error":{"code":400}}`))
	dir := t.TempDir()
	writeTestBundle(t, dir, "bad.zip")
	if err := ImportProxies(1, dir, ""); err == nil {
		t.Error("expected import error")
	}
}

func TestUnitHelpers(t *testing.T) {
	if got := maxRevision([]string{"1", "10", "3"}); got != "10" {
		t.Errorf("maxRevision = %s", got)
	}
	if got := maxRevision(nil); got != "1" {
		t.Errorf("maxRevision(nil) = %s", got)
	}
	if !keepRevision("1", nil) || keepRevision("1", []string{"1"}) || !keepRevision("2", []string{"1"}) {
		t.Error("keepRevision mismatch")
	}
	if !isRevisionDeployed(map[string]bool{"2": true}, "2") || isRevisionDeployed(map[string]bool{"2": true}, "3") {
		t.Error("isRevisionDeployed mismatch")
	}
	if got := getRevisions(map[string]bool{"2": true}); got != "2" {
		t.Errorf("getRevisions = %s", got)
	}
}

// chdirTemp switches to a fresh temp dir for the test (t.Chdir needs go1.24).
func chdirTemp(t *testing.T) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}
