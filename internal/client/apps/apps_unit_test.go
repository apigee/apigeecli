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

package apps

import (
	"encoding/json"
	"internal/client/clienttest"
	"internal/client/developers"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

const appsBasePath = "/v1/organizations/test-org"

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(appsBasePath+"/apps/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != appsBasePath+"/apps/app-123" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"appId":"app-123","name":"my-app"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("app-123")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if out["appId"] != "app-123" || out["name"] != "my-app" {
		t.Errorf("unexpected response: %v", out)
	}
}

func TestUnitGetNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(appsBasePath+"/apps/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(appsBasePath+"/apps", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		q := r.URL.Query()
		if q.Get("expand") != "false" {
			t.Errorf("expand = %q, want false", q.Get("expand"))
		}
		if q.Get("includeCred") != "" {
			t.Errorf("includeCred = %q, want unset", q.Get("includeCred"))
		}
		if q.Get("rows") != "" || q.Get("pageSize") != "" {
			t.Errorf("unexpected paging params: %v", q)
		}
		_, _ = w.Write([]byte(`{"app":[{"appId":"a1"},{"appId":"a2"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List(false, false, -1, "", "", "", "", "", -1, "", "")
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	var out apps
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if len(out.Apps) != 2 || out.Apps[0].AppID != "a1" || out.Apps[1].AppID != "a2" {
		t.Errorf("unexpected response: %+v", out)
	}
}

func TestUnitListWithParams(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(appsBasePath+"/apps", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		want := map[string]string{
			"expand":      "true",
			"includeCred": "true",
			"rows":        "5",
			"startKey":    "k1",
			"ids":         "a1,a2",
			"keyStatus":   "approved",
			"apiProduct":  "prod",
			"pageSize":    "10",
			"pageToken":   "tok",
			"filter":      "name=x",
		}
		for k, v := range want {
			if q.Get(k) != v {
				t.Errorf("query %s = %q, want %q", k, q.Get(k), v)
			}
		}
		_, _ = w.Write([]byte(`{"app":[]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(true, true, 5, "", "k1", "a1,a2", "approved", "prod", 10, "tok", "name=x"); err != nil {
		t.Fatalf("List returned error: %v", err)
	}
}

func TestUnitListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(appsBasePath+"/apps", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(false, false, -1, "", "", "", "", "", -1, "", ""); err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(appsBasePath+"/developers/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != appsBasePath+"/developers/dev-1/apps/my-app" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"my-app"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Delete("my-app", "dev-1")
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if out["name"] != "my-app" {
		t.Errorf("unexpected response: %v", out)
	}
}

func TestUnitDeleteNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(appsBasePath+"/developers/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("missing", "dev-1"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

type reqRecord struct {
	Method string
	Path   string
	Query  string
	Body   string
	CType  string
}

type recorder struct {
	mu   sync.Mutex
	reqs []reqRecord
	resp func(r *http.Request) (int, string)
}

func newRecorder(status int, body string) *recorder {
	return &recorder{resp: func(*http.Request) (int, string) { return status, body }}
}

func (rc *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	rc.mu.Lock()
	rc.reqs = append(rc.reqs, reqRecord{r.Method, r.URL.Path, r.URL.RawQuery, string(b), r.Header.Get("Content-Type")})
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

func TestUnitCreate(t *testing.T) {
	rec := newRecorder(200, `{"name":"my-app"}`)
	clienttest.SetupMockClient(t, rec)

	_, err := Create("my-app", "dev@example.com", "3600", "https://cb", []string{"prod1"}, []string{"read"}, map[string]string{"k": "v"})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != appsBasePath+"/developers/dev@example.com/apps" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	var body appPayload
	if err := json.Unmarshal([]byte(got.Body), &body); err != nil {
		t.Fatalf("bad body %q: %v", got.Body, err)
	}
	if body.Name != "my-app" || body.CallbackURL != "https://cb" || body.KeyExpiresIn != "3600" ||
		len(body.APIProducts) != 1 || body.APIProducts[0] != "prod1" ||
		len(body.Scopes) != 1 || len(body.Attributes) != 1 || body.Attributes[0].Name != "k" || body.Attributes[0].Value != "v" {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestUnitCreateMinimal(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Create("a", "d@x.com", "", "", nil, nil, nil); err != nil {
		t.Fatalf("error: %v", err)
	}
	if got := rec.last().Body; got != `{"name":"a"}` {
		t.Errorf("body = %s", got)
	}
}

func TestUnitCreateError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(409, `{"error":{"code":409}}`))
	if _, err := Create("a", "d@x.com", "", "", nil, nil, nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitUpdate(t *testing.T) {
	rec := newRecorder(200, `{"name":"my-app"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Update("my-app", "dev@example.com", "", "https://cb2", []string{"p"}, nil, nil); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPut || got.Path != appsBasePath+"/developers/dev@example.com/apps/my-app" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	if !strings.Contains(got.Body, `"callbackUrl":"https://cb2"`) {
		t.Errorf("body = %s", got.Body)
	}
}

func TestUnitUpdateError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(404, `{"error":{"code":404}}`))
	if _, err := Update("a", "d@x.com", "", "", nil, nil, nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitManage(t *testing.T) {
	for _, action := range []string{"approve", "revoke"} {
		t.Run(action, func(t *testing.T) {
			rec := newRecorder(204, ``)
			clienttest.SetupMockClient(t, rec)
			if _, err := Manage("my-app", "dev@example.com", action); err != nil {
				t.Fatalf("Manage error: %v", err)
			}
			got := rec.last()
			if got.Method != http.MethodPost || got.Path != appsBasePath+"/developers/dev@example.com/apps/my-app" {
				t.Errorf("got %s %s", got.Method, got.Path)
			}
			if got.Query != "action="+action {
				t.Errorf("query = %s", got.Query)
			}
			if got.CType != "application/octet-stream" {
				t.Errorf("content type = %s", got.CType)
			}
		})
	}
}

func TestUnitManageInvalidAction(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Manage("a", "d@x.com", "bogus"); err == nil {
		t.Fatal("expected error for invalid action")
	}
	if rec.count() != 0 {
		t.Errorf("no requests expected, got %d", rec.count())
	}
}

func TestUnitSearchApp(t *testing.T) {
	rec := newRecorder(200, `{"app":[{"name":"other","appId":"1"},{"name":"my-app","appId":"2"}]}`)
	clienttest.SetupMockClient(t, rec)
	resp, err := SearchApp("my-app")
	if err != nil {
		t.Fatalf("SearchApp error: %v", err)
	}
	got := rec.last()
	if got.Path != appsBasePath+"/apps" || got.Query != "filter=appName%3Dmy-app" {
		t.Errorf("got %s ?%s", got.Path, got.Query)
	}
	if !strings.Contains(string(resp), `"appId":"2"`) || strings.Contains(string(resp), `"appId":"1"`) {
		t.Errorf("unexpected filtered result: %s", resp)
	}
}

func TestUnitSearchAppNotFound(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(200, `{"app":[{"name":"other"}]}`))
	resp, err := SearchApp("missing")
	if err != nil {
		t.Fatalf("SearchApp error: %v", err)
	}
	// no match: the filtered result is empty
	if strings.Contains(string(resp), "other") {
		t.Errorf("resp = %s", resp)
	}
}

func TestUnitSearchAppError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{"error":{"code":500}}`))
	if _, err := SearchApp("x"); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitListApps(t *testing.T) {
	rec := newRecorder(200, `{"app":[]}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListApps("prod1"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != appsBasePath+"/apps" || got.Query != "apiProduct=prod1" {
		t.Errorf("got %s %s ?%s", got.Method, got.Path, got.Query)
	}
}

func TestUnitListAppsError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{}`))
	if _, err := ListApps("p"); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitGenerateKey(t *testing.T) {
	rec := newRecorder(200, `{"credentials":[]}`)
	clienttest.SetupMockClient(t, rec)
	_, err := GenerateKey("my-app", "dev-id", []string{"p1", "p2"}, "https://cb", "7200", []string{"s1"})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != appsBasePath+"/developers/dev-id/apps/my-app" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	var body appPayload
	if err := json.Unmarshal([]byte(got.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.Name != "my-app" || len(body.APIProducts) != 2 || body.CallbackURL != "https://cb" || body.KeyExpiresIn != "7200" || len(body.Scopes) != 1 {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestUnitGenerateKeyError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(400, `{}`))
	if _, err := GenerateKey("a", "d", nil, "", "", nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitExport(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if r.URL.Path == appsBasePath+"/apps" {
			return 200, `{"app":[{"appId":"a1"},{"appId":"a2"},{"appId":"a3"}]}`
		}
		return 200, `{"appId":"` + r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:] + `"}`
	}}
	clienttest.SetupMockClient(t, rec)

	payload, err := Export(2)
	if err != nil {
		t.Fatalf("Export error: %v", err)
	}
	if len(payload) != 3 {
		t.Fatalf("payload len = %d, want 3", len(payload))
	}
	seen := map[string]bool{}
	for _, p := range payload {
		var m map[string]string
		if err := json.Unmarshal(p, &m); err != nil {
			t.Fatal(err)
		}
		seen[m["appId"]] = true
	}
	for _, id := range []string{"a1", "a2", "a3"} {
		if !seen[id] {
			t.Errorf("missing exported app %s", id)
		}
	}
}

func TestUnitExportEmpty(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(200, `{"app":[]}`))
	payload, err := Export(3)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(payload) != 0 {
		t.Errorf("payload len = %d", len(payload))
	}
}

func TestUnitExportListError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{}`))
	if _, err := Export(2); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitExportBadJSON(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(200, `nope`))
	if _, err := Export(2); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitCreateKey(t *testing.T) {
	rec := newRecorder(200, `{"consumerKey":"ck"}`)
	clienttest.SetupMockClient(t, rec)
	_, err := CreateKey("dev@example.com", "my-app", "ck", "cs", nil, []string{"s"}, "100", map[string]string{"a": "b"})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != appsBasePath+"/developers/dev@example.com/apps/my-app/keys" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	var body keyPayload
	if err := json.Unmarshal([]byte(got.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.ConsumerKey != "ck" || body.ConsumerSecret != "cs" || body.ExpiresInSecs != "100" || len(body.Attributes) != 1 {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestUnitCreateKeyWithProducts(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if r.Method == http.MethodGet {
			return 200, `{"consumerKey":"ck","apiProducts":[{"apiproduct":"old"}]}`
		}
		return 200, `{}`
	}}
	clienttest.SetupMockClient(t, rec)
	if _, err := CreateKey("d@x.com", "app", "ck", "cs", []string{"new"}, nil, "", nil); err != nil {
		t.Fatalf("error: %v", err)
	}
	// create key POST, GET key, DELETE old product, PUT new products
	methods := []string{}
	for _, r := range rec.reqs {
		methods = append(methods, r.Method)
	}
	want := []string{"POST", "GET", "DELETE", "PUT"}
	if strings.Join(methods, ",") != strings.Join(want, ",") {
		t.Errorf("methods = %v, want %v", methods, want)
	}
}

func TestUnitCreateKeyError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(400, `{}`))
	if _, err := CreateKey("d@x.com", "app", "ck", "cs", nil, nil, "", nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitDeleteKey(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := DeleteKey("d@x.com", "app", "ck"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodDelete || got.Path != appsBasePath+"/developers/d@x.com/apps/app/keys/ck" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestUnitGetKey(t *testing.T) {
	rec := newRecorder(200, `{"consumerKey":"ck"}`)
	clienttest.SetupMockClient(t, rec)
	resp, err := GetKey("d@x.com", "app", "ck")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(string(resp), "ck") {
		t.Errorf("resp = %s", resp)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != appsBasePath+"/developers/d@x.com/apps/app/keys/ck" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestUnitUpdateKey(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if r.Method == http.MethodGet {
			return 200, `{"consumerKey":"ck","apiProducts":[{"apiproduct":"a"},{"apiproduct":"b"}]}`
		}
		return 200, `{}`
	}}
	clienttest.SetupMockClient(t, rec)
	if _, err := UpdateKey("d@x.com", "app", "ck", []string{"c"}, []string{"s"}, map[string]string{"x": "y"}); err != nil {
		t.Fatalf("error: %v", err)
	}
	var deleted []string
	for _, r := range rec.reqs {
		if r.Method == http.MethodDelete {
			deleted = append(deleted, r.Path)
		}
	}
	if len(deleted) != 2 || !strings.HasSuffix(deleted[0], "/apiproducts/a") || !strings.HasSuffix(deleted[1], "/apiproducts/b") {
		t.Errorf("deleted = %v", deleted)
	}
	got := rec.last()
	if got.Method != http.MethodPut || !strings.Contains(got.Body, `"apiProducts":["c"]`) {
		t.Errorf("last = %+v", got)
	}
}

func TestUnitUpdateKeyErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(404, `{}`))
	if _, err := UpdateKey("d@x.com", "app", "ck", nil, nil, nil); err == nil {
		t.Error("expected get error")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `bad`))
	if _, err := UpdateKey("d@x.com", "app", "ck", nil, nil, nil); err == nil {
		t.Error("expected json error")
	}
}

func TestUnitManageKey(t *testing.T) {
	tests := []struct {
		name, product, wantPath string
	}{
		{"key", "", "/developers/d@x.com/apps/app/keys/ck"},
		{"product", "prod", "/developers/d@x.com/apps/app/keys/ck/apiproducts/prod"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := newRecorder(204, ``)
			clienttest.SetupMockClient(t, rec)
			if _, err := ManageKey("d@x.com", "app", "ck", "revoke", tc.product); err != nil {
				t.Fatalf("error: %v", err)
			}
			got := rec.last()
			if got.Method != http.MethodPost || got.Path != appsBasePath+tc.wantPath || got.Query != "action=revoke" {
				t.Errorf("got %s %s ?%s", got.Method, got.Path, got.Query)
			}
		})
	}
}

func TestUnitManageKeyInvalidAction(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(200, `{}`))
	if _, err := ManageKey("d@x.com", "app", "ck", "nope", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitGetNewDeveloperIdErrors(t *testing.T) {
	if _, _, err := getNewDeveloperId("", developers.Appdevelopers{}); err == nil {
		t.Error("expected error for empty id")
	}
	if _, _, err := getNewDeveloperId("old", developers.Appdevelopers{}); err == nil {
		t.Error("expected error for unknown developer")
	}
}

func TestUnitReadAppsFileMissing(t *testing.T) {
	if _, _, err := readAppsFile("/nonexistent/apps.json", "/nonexistent/devs.json"); err == nil {
		t.Error("expected error")
	}
}

func TestUnitImportMissingFile(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(200, `{}`))
	if err := Import(1, "/nonexistent/apps.json", "/nonexistent/devs.json"); err == nil {
		t.Error("expected error")
	}
}
