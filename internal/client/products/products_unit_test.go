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

package products

import (
	"encoding/json"
	"internal/client/clienttest"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestUnitProductsGet(t *testing.T) {
	var gotMethod, gotPath string
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/organizations/test-org/apiproducts/my-product", func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"my-product"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("my-product")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if gotMethod != http.MethodGet {
		t.Errorf("method = %q, want GET", gotMethod)
	}
	if gotPath != "/v1/organizations/test-org/apiproducts/my-product" {
		t.Errorf("path = %q", gotPath)
	}
	if !strings.Contains(string(resp), `"name":"my-product"`) {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitProductsGetNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"code":404,"message":"not found"}}`, http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("missing"); err == nil {
		t.Fatal("expected error for HTTP 404, got nil")
	}
}

func TestUnitProductsList(t *testing.T) {
	tests := []struct {
		name       string
		count      int
		startKey   string
		expand     bool
		space      string
		wantQuery  map[string]string
		absentKeys []string
	}{
		{
			name:       "defaults",
			count:      -1,
			wantQuery:  map[string]string{"expand": "false"},
			absentKeys: []string{"count", "startKey", "space"},
		},
		{
			name:      "all params",
			count:     10,
			startKey:  "abc",
			expand:    true,
			space:     "my-space",
			wantQuery: map[string]string{"expand": "true", "count": "10", "startKey": "abc", "space": "my-space"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			var gotQuery map[string][]string
			mux := http.NewServeMux()
			mux.HandleFunc("/v1/organizations/test-org/apiproducts", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.Query()
				_, _ = w.Write([]byte(`{"apiProduct":[{"name":"p1"}]}`))
			})
			clienttest.SetupMockClient(t, mux)

			resp, err := List(tc.count, tc.startKey, tc.expand, tc.space)
			if err != nil {
				t.Fatalf("List returned error: %v", err)
			}
			if gotMethod != http.MethodGet {
				t.Errorf("method = %q, want GET", gotMethod)
			}
			if gotPath != "/v1/organizations/test-org/apiproducts" {
				t.Errorf("path = %q", gotPath)
			}
			for k, v := range tc.wantQuery {
				if got := gotQuery[k]; len(got) != 1 || got[0] != v {
					t.Errorf("query %q = %v, want %q", k, got, v)
				}
			}
			for _, k := range tc.absentKeys {
				if _, ok := gotQuery[k]; ok {
					t.Errorf("query %q should be absent, got %v", k, gotQuery[k])
				}
			}
			if !strings.Contains(string(resp), `"p1"`) {
				t.Errorf("unexpected response: %s", resp)
			}
		})
	}
}

func TestUnitProductsDelete(t *testing.T) {
	var gotMethod, gotPath string
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/organizations/test-org/apiproducts/my-product", func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		_, _ = w.Write([]byte(`{"name":"my-product"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Delete("my-product")
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
	if gotPath != "/v1/organizations/test-org/apiproducts/my-product" {
		t.Errorf("path = %q", gotPath)
	}
	if !strings.Contains(string(resp), "my-product") {
		t.Errorf("unexpected response: %s", resp)
	}
}

type reqRecord struct {
	Method string
	Path   string
	Query  string
	Body   string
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

const prodBasePath = "/v1/organizations/test-org/apiproducts"

func TestUnitProductsCreate(t *testing.T) {
	rec := newRecorder(200, `{"name":"p1"}`)
	clienttest.SetupMockClient(t, rec)
	_, err := Create(APIProduct{
		Name:         "p1",
		DisplayName:  "Product 1",
		ApprovalType: "auto",
		Environments: []string{"test-env"},
		Proxies:      []string{"proxy1"},
		Attributes:   []Attribute{{Name: "access", Value: "public"}},
	})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != prodBasePath {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	var p APIProduct
	if err := json.Unmarshal([]byte(got.Body), &p); err != nil {
		t.Fatal(err)
	}
	if p.Name != "p1" || p.DisplayName != "Product 1" || p.ApprovalType != "auto" || len(p.Proxies) != 1 || len(p.Attributes) != 1 {
		t.Errorf("unexpected body: %+v", p)
	}
}

func TestUnitProductsCreateError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(409, `{"error":{"code":409}}`))
	if _, err := Create(APIProduct{Name: "p1"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitProductsUpdate(t *testing.T) {
	rec := newRecorder(200, `{"name":"p1"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Update(APIProduct{Name: "p1", Description: "new"}); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPut || got.Path != prodBasePath+"/p1" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	if !strings.Contains(got.Body, `"description":"new"`) {
		t.Errorf("body = %s", got.Body)
	}
}

func TestUnitProductsUpsert(t *testing.T) {
	// product missing: GET 404 then POST create
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if r.Method == http.MethodGet {
			return 404, `{"error":{"code":404}}`
		}
		return 200, `{}`
	}}
	clienttest.SetupMockClient(t, rec)
	if _, err := upsert(APIProduct{Name: "p1"}, UPSERT); err != nil {
		t.Fatalf("error: %v", err)
	}
	if got := rec.last(); got.Method != http.MethodPost || got.Path != prodBasePath {
		t.Errorf("missing product: got %s %s", got.Method, got.Path)
	}

	// product exists: GET 200 then PUT update
	rec = newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := upsert(APIProduct{Name: "p1"}, UPSERT); err != nil {
		t.Fatalf("error: %v", err)
	}
	if got := rec.last(); got.Method != http.MethodPut || got.Path != prodBasePath+"/p1" {
		t.Errorf("existing product: got %s %s", got.Method, got.Path)
	}
}

func TestUnitProductsMove(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Move("p1", "space1"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != prodBasePath+"/p1/:move" || got.Query != "space=space1" {
		t.Errorf("got %s %s ?%s", got.Method, got.Path, got.Query)
	}
}

func TestUnitProductsUpdateAttribute(t *testing.T) {
	rec := newRecorder(200, `{"name":"k","value":"v"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := UpdateAttribute("p1", "k", "v"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != prodBasePath+"/p1/attributes/k" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(got.Body), &body); err != nil || body["name"] != "k" || body["value"] != "v" {
		t.Errorf("body = %q err = %v", got.Body, err)
	}
}

func TestUnitProductsDeleteAttribute(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := DeleteAttribute("p1", "k"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodDelete || got.Path != prodBasePath+"/p1/attributes/k" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestUnitProductsGetAttribute(t *testing.T) {
	rec := newRecorder(200, `{"name":"k","value":"v"}`)
	clienttest.SetupMockClient(t, rec)
	resp, err := GetAttribute("p1", "k")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(string(resp), `"value":"v"`) {
		t.Errorf("resp = %s", resp)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != prodBasePath+"/p1/attributes/k" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestUnitProductsListAttributes(t *testing.T) {
	rec := newRecorder(200, `{"attribute":[]}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListAttributes("p1"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != prodBasePath+"/p1/attributes" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestUnitProductsAttributeErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(404, `{"error":{"code":404}}`))
	if _, err := GetAttribute("p", "k"); err == nil {
		t.Error("GetAttribute: expected error")
	}
	if _, err := DeleteAttribute("p", "k"); err == nil {
		t.Error("DeleteAttribute: expected error")
	}
	if _, err := UpdateAttribute("p", "k", "v"); err == nil {
		t.Error("UpdateAttribute: expected error")
	}
	if _, err := ListAttributes("p"); err == nil {
		t.Error("ListAttributes: expected error")
	}
	if _, err := Move("p", "s"); err == nil {
		t.Error("Move: expected error")
	}
}

func TestUnitProductsListFilterNoFilter(t *testing.T) {
	// A single-item page ends pagination.
	rec := newRecorder(200, `{"apiProduct":[{"name":"a"}]}`)
	clienttest.SetupMockClient(t, rec)
	resp, err := ListFilter(map[string]string{}, "sp")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(string(resp), `"name":"a"`) {
		t.Errorf("resp = %s", resp)
	}
	got := rec.last()
	if got.Path != prodBasePath || !strings.Contains(got.Query, "expand=true") || !strings.Contains(got.Query, "space=sp") {
		t.Errorf("got %s ?%s", got.Path, got.Query)
	}
}

func TestUnitProductsListFilterByProxy(t *testing.T) {
	body := `{"apiProduct":[{"name":"match","operationGroup":{"operationConfigType":"proxy","operationConfigs":[{"apiSource":"my-proxy"}]}}]}`
	clienttest.SetupMockClient(t, newRecorder(200, body))
	resp, err := ListFilter(map[string]string{"proxy": "my-proxy"}, "")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(string(resp), `"name":"match"`) {
		t.Errorf("resp = %s", resp)
	}

	clienttest.SetupMockClient(t, newRecorder(200, body))
	resp, err = ListFilter(map[string]string{"proxy": "other"}, "")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if strings.Contains(string(resp), "match") {
		t.Errorf("unexpected match: %s", resp)
	}
}

func TestUnitProductsListFilterError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{}`))
	if _, err := ListFilter(map[string]string{}, ""); err == nil {
		t.Fatal("expected error")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `bad json`))
	if _, err := ListFilter(map[string]string{}, ""); err == nil {
		t.Fatal("expected json error")
	}
}

func TestUnitProductsExport(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if r.URL.Path == prodBasePath {
			return 200, `{"apiProduct":[{"name":"a"},{"name":"b"},{"name":"c"}]}`
		}
		return 200, `{"name":"` + r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:] + `"}`
	}}
	clienttest.SetupMockClient(t, rec)
	payload, err := Export(2, "sp")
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
		seen[m["name"]] = true
	}
	for _, n := range []string{"a", "b", "c"} {
		if !seen[n] {
			t.Errorf("missing %s", n)
		}
	}
	rec.mu.Lock()
	first := rec.reqs[0]
	rec.mu.Unlock()
	if first.Query != "space=sp" {
		t.Errorf("list query = %s", first.Query)
	}
}

func TestUnitProductsExportErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{}`))
	if _, err := Export(2, ""); err == nil {
		t.Error("expected list error")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `bad`))
	if _, err := Export(2, ""); err == nil {
		t.Error("expected json error")
	}
}

func TestUnitProductsImport(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	file := filepath.Join(t.TempDir(), "products.json")
	if err := os.WriteFile(file, []byte(`[{"name":"a"},{"name":"b"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Import(2, file, false); err != nil {
		t.Fatalf("Import error: %v", err)
	}
	if rec.count() != 2 {
		t.Errorf("expected 2 creates, got %d", rec.count())
	}
	for _, r := range rec.reqs {
		if r.Method != http.MethodPost || r.Path != prodBasePath {
			t.Errorf("unexpected request %+v", r)
		}
	}
}

func TestUnitProductsImportUpsert(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	file := filepath.Join(t.TempDir(), "products.json")
	if err := os.WriteFile(file, []byte(`[{"name":"a"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Import(1, file, true); err != nil {
		t.Fatalf("Import error: %v", err)
	}
	// GET (exists) then PUT
	if rec.count() != 2 || rec.last().Method != http.MethodPut {
		t.Errorf("reqs = %+v", rec.reqs)
	}
}

func TestUnitProductsImportErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(409, `{"error":{"code":409}}`))
	dir := t.TempDir()
	file := filepath.Join(dir, "products.json")
	if err := os.WriteFile(file, []byte(`[{"name":"a"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Import(1, file, false); err == nil {
		t.Error("expected create error")
	}
	if err := Import(1, filepath.Join(dir, "missing.json"), false); err == nil {
		t.Error("expected missing file error")
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Import(1, bad, false); err == nil {
		t.Error("expected json error")
	}
}
