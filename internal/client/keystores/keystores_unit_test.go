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

package keystores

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

const unitBasePath = "/v1/organizations/test-org/environments/test-env/keystores"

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
	unitServe(t, http.MethodGet, unitBasePath+"/ks1", http.StatusOK, `{"name":"ks1","aliases":[]}`)

	resp, err := Get("ks1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	unitWantBody(t, resp, `"name":"ks1"`)
}

func TestUnitGetError(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath+"/ks1", http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := Get("ks1"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitList(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusOK, `["ks1","ks2"]`)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	unitWantBody(t, resp, `"ks2"`)
}

func TestUnitListError(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := List(); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitDelete(t *testing.T) {
	unitServe(t, http.MethodDelete, unitBasePath+"/ks1", http.StatusOK, `{"name":"ks1"}`)

	resp, err := Delete("ks1")
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	unitWantBody(t, resp, `"name":"ks1"`)
}

func TestUnitDeleteError(t *testing.T) {
	unitServe(t, http.MethodDelete, unitBasePath+"/ks1", http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := Delete("ks1"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitCreate(t *testing.T) {
	unitServe(t, http.MethodPost, unitBasePath, http.StatusOK, `{"name":"ks1"}`)

	resp, err := Create("ks1")
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	unitWantBody(t, resp, `"name":"ks1"`)
}

func TestUnitCreateError(t *testing.T) {
	unitServe(t, http.MethodPost, unitBasePath, http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := Create("ks1"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitCreateBody(t *testing.T) {
	var gotBody map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{"name":"ks1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("ks1"); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if gotBody["name"] != "ks1" {
		t.Errorf("body name = %v, want ks1", gotBody["name"])
	}
}

func TestUnitExport(t *testing.T) {
	var mu sync.Mutex
	var requested []string
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`["ks1","ks2"]`))
	})
	mux.HandleFunc(unitBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requested = append(requested, r.URL.Path)
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/ks1/aliases"):
			_, _ = w.Write([]byte(`["alias1"]`))
		case strings.HasSuffix(r.URL.Path, "/ks2/aliases"):
			_, _ = w.Write([]byte(`[]`))
		case strings.HasSuffix(r.URL.Path, "/ks1/aliases/alias1/certificate"):
			_, _ = w.Write([]byte("-----BEGIN CERTIFICATE-----\nabc\n-----END CERTIFICATE-----\n"))
		default:
			http.NotFound(w, r)
		}
	})
	clienttest.SetupMockClient(t, mux)

	folder := t.TempDir()
	if err := Export(folder); err != nil {
		t.Fatalf("Export returned error: %v", err)
	}
	for _, ks := range []string{"ks1", "ks2"} {
		matches, _ := filepath.Glob(filepath.Join(folder, "keystore*"+ks))
		if len(matches) != 1 {
			t.Errorf("expected one folder for %s, got %v", ks, matches)
		}
	}
	crts, _ := filepath.Glob(filepath.Join(folder, "keystore*ks1", "alias1.crt"))
	if len(crts) != 1 {
		t.Errorf("expected alias1.crt to be downloaded, requests: %v", requested)
	}
}

func TestUnitExportErrors(t *testing.T) {
	t.Run("list fails", func(t *testing.T) {
		unitServe(t, http.MethodGet, unitBasePath, http.StatusInternalServerError, `{"error":{"code":500}}`)
		if err := Export(t.TempDir()); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		unitServe(t, http.MethodGet, unitBasePath, http.StatusOK, `not json`)
		if err := Export(t.TempDir()); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("alias list fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(unitBasePath, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`["ks1"]`))
		})
		mux.HandleFunc(unitBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"code":500}}`))
		})
		clienttest.SetupMockClient(t, mux)
		if err := Export(t.TempDir()); err == nil {
			t.Fatal("expected error")
		}
	})
}

func writeKeystoresFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "keystores.json")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUnitImport(t *testing.T) {
	var mu sync.Mutex
	got := map[string]bool{}
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		mu.Lock()
		got[r.URL.Query().Get("name")] = true
		mu.Unlock()
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if err := Import(2, writeKeystoresFile(t, `["ks1","ks2","ks3"]`)); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if len(got) != 3 || !got["ks1"] || !got["ks2"] || !got["ks3"] {
		t.Errorf("imported %v, want ks1, ks2, ks3", got)
	}
}

func TestUnitImportConflictIgnored(t *testing.T) {
	unitServe(t, http.MethodPost, unitBasePath, http.StatusConflict, `{"error":{"code":409}}`)
	if err := Import(1, writeKeystoresFile(t, `["ks1"]`)); err != nil {
		t.Fatalf("Import should ignore 409, got: %v", err)
	}
}

func TestUnitImportServerError(t *testing.T) {
	unitServe(t, http.MethodPost, unitBasePath, http.StatusInternalServerError, `{"error":{"code":500}}`)
	if err := Import(1, writeKeystoresFile(t, `["ks1"]`)); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitImportFileErrors(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if err := Import(1, "/nonexistent/keystores.json"); err == nil {
		t.Fatal("expected error for missing file")
	}
	if err := Import(1, writeKeystoresFile(t, `{"not":"a list"}`)); err == nil {
		t.Fatal("expected error for wrong JSON shape")
	}
}
