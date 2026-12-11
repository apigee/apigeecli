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

package references

import (
	"internal/client/clienttest"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const unitBasePath = "/v1/organizations/test-org/environments/test-env/references"

// unitServe starts a mock server that checks the method and path of every
// request and replies with the given status and body.
func unitServe(t *testing.T, wantMethod, wantPath string, code int, body string) {
	t.Helper()
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != wantMethod {
			t.Errorf("method = %s, want %s", r.Method, wantMethod)
		}
		if r.URL.Path != wantPath {
			t.Errorf("path = %s, want %s", r.URL.Path, wantPath)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, h)
	mux.HandleFunc(unitBasePath+"/", h)
	clienttest.SetupMockClient(t, mux)
}

func unitWantBody(t *testing.T, got []byte, want string) {
	t.Helper()
	if !strings.Contains(string(got), want) {
		t.Errorf("response = %s, want it to contain %s", got, want)
	}
}

func TestUnitGet(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath+"/ref1", http.StatusOK, `{"name":"ref1","refers":"ks1","resourceType":"KeyStore"}`)

	resp, err := Get("ref1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	unitWantBody(t, resp, `"refers":"ks1"`)
}

func TestUnitGetError(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath+"/ref1", http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := Get("ref1"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitList(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusOK, `["ref1","ref2"]`)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	unitWantBody(t, resp, `"ref2"`)
}

func TestUnitListError(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := List(); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitDelete(t *testing.T) {
	unitServe(t, http.MethodDelete, unitBasePath+"/ref1", http.StatusOK, `{"name":"ref1"}`)

	resp, err := Delete("ref1")
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	unitWantBody(t, resp, `"name":"ref1"`)
}

func TestUnitDeleteError(t *testing.T) {
	unitServe(t, http.MethodDelete, unitBasePath+"/ref1", http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := Delete("ref1"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitCreate(t *testing.T) {
	var gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"name":"ref1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("ref1", "a ref", "KeyStore", "ks1")
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	unitWantBody(t, resp, `"name":"ref1"`)
	for _, want := range []string{`"name":"ref1"`, `"description":"a ref"`, `"resourceType":"KeyStore"`, `"refers":"ks1"`} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("request body %s missing %s", gotBody, want)
		}
	}
}

func TestUnitCreateError(t *testing.T) {
	unitServe(t, http.MethodPost, unitBasePath, http.StatusConflict, `{"error":{"code":409,"message":"exists"}}`)

	if _, err := Create("ref1", "", "KeyStore", "ks1"); err == nil {
		t.Fatal("expected error on 409, got nil")
	}
}

func TestUnitUpdate(t *testing.T) {
	var gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath+"/ref1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"name":"ref1","refers":"ks2"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Update("ref1", "", "KeyStore", "ks2")
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	unitWantBody(t, resp, `"refers":"ks2"`)
	if !strings.Contains(gotBody, `"refers":"ks2"`) {
		t.Errorf("request body %s missing refers", gotBody)
	}
	if strings.Contains(gotBody, "description") {
		t.Errorf("empty description should be omitted: %s", gotBody)
	}
}

func TestUnitUpdateError(t *testing.T) {
	unitServe(t, http.MethodPut, unitBasePath+"/ref1", http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := Update("ref1", "", "KeyStore", "ks2"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitExport(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`["ref1","ref2"]`))
	})
	mux.HandleFunc(unitBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, unitBasePath+"/")
		_, _ = w.Write([]byte(`{"name":"` + name + `"}`))
	})
	clienttest.SetupMockClient(t, mux)

	payload, err := Export(2)
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}
	if len(payload) != 2 {
		t.Fatalf("got %d payloads, want 2", len(payload))
	}
	all := string(payload[0]) + string(payload[1])
	if !strings.Contains(all, "ref1") || !strings.Contains(all, "ref2") {
		t.Errorf("unexpected payloads: %s", all)
	}
}

func TestUnitExportListError(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusForbidden, `{"error":{"code":403,"message":"denied"}}`)

	if _, err := Export(1); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestUnitExportBadList(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusOK, `{"not":"a list"}`)

	if _, err := Export(1); err == nil {
		t.Fatal("expected unmarshal error, got nil")
	}
}

func TestUnitExportGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`["ref1"]`))
	})
	mux.HandleFunc(unitBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Export(1); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestUnitImport(t *testing.T) {
	var mu sync.Mutex
	methods := map[string]string{}
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`["existing"]`))
			return
		}
		methods["new"] = r.Method
		_, _ = w.Write([]byte(`{"name":"new"}`))
	})
	mux.HandleFunc(unitBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		methods["existing"] = r.Method
		_, _ = w.Write([]byte(`{"name":"existing"}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := filepath.Join(t.TempDir(), "refs.json")
	if err := os.WriteFile(f, []byte(`[{"name":"new","resourceType":"KeyStore","refers":"a"},{"name":"existing","resourceType":"KeyStore","refers":"b"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(2, f); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if methods["new"] != http.MethodPost {
		t.Errorf("new ref method = %q, want POST", methods["new"])
	}
	if methods["existing"] != http.MethodPut {
		t.Errorf("existing ref method = %q, want PUT", methods["existing"])
	}
}

func TestUnitImportFileMissing(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusOK, `[]`)

	if err := Import(1, filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestUnitImportBadFile(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusOK, `[]`)

	f := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(f, []byte(`not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(1, f); err == nil {
		t.Fatal("expected error for bad JSON, got nil")
	}
}

func TestUnitImportServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := filepath.Join(t.TempDir(), "refs.json")
	if err := os.WriteFile(f, []byte(`[{"name":"x","resourceType":"KeyStore","refers":"a"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(1, f); err == nil {
		t.Fatal("expected error on HTTP 500, got nil")
	}
}

func TestUnitImportListBadJSON(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusOK, `{"x":1}`)

	f := filepath.Join(t.TempDir(), "refs.json")
	if err := os.WriteFile(f, []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(1, f); err == nil {
		t.Fatal("expected error on bad list JSON, got nil")
	}
}
