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

package envgroups

import (
	"internal/client/clienttest"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const egPath = "/v1/organizations/test-org/envgroups"

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != egPath+"/eg1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"eg1","hostnames":["example.com"]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("eg1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "example.com") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/", func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc(egPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"environmentGroups":[{"name":"eg1"},{"name":"eg2"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "eg1") || !strings.Contains(string(resp), "eg2") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(); err == nil {
		t.Fatal("expected error on 403, got nil")
	}
}

func TestUnitCreate(t *testing.T) {
	var gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc(egPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"name":"eg1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("eg1", []string{"a.example.com", "b.example.com"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "eg1") {
		t.Errorf("unexpected response: %s", resp)
	}
	if !strings.Contains(gotBody, `"hostnames":["a.example.com","b.example.com"]`) || !strings.Contains(gotBody, `"name":"eg1"`) {
		t.Errorf("unexpected request body: %s", gotBody)
	}
}

func TestUnitCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"exists"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("eg1", nil); err == nil {
		t.Fatal("expected error on 409, got nil")
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != egPath+"/eg1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"eg1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Delete("eg1")
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	if !strings.Contains(string(resp), "eg1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDeleteError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitPatchHosts(t *testing.T) {
	var gotBody, gotQuery, gotCT string
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s, want PATCH", r.Method)
		}
		if r.URL.Path != egPath+"/eg1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		gotQuery = r.URL.Query().Get("updateMask")
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"name":"eg1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := PatchHosts("eg1", []string{"c.example.com"}); err != nil {
		t.Fatalf("PatchHosts returned error: %v", err)
	}
	if gotQuery != "hostnames" {
		t.Errorf("updateMask = %q, want hostnames", gotQuery)
	}
	if gotCT != "application/merge-patch+json" {
		t.Errorf("content-type = %q", gotCT)
	}
	if !strings.Contains(gotBody, `"hostnames":["c.example.com"]`) {
		t.Errorf("unexpected body: %s", gotBody)
	}
}

func TestUnitPatchHostsError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"bad"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := PatchHosts("eg1", []string{"x"}); err == nil {
		t.Fatal("expected error on 400, got nil")
	}
}

func TestUnitAttach(t *testing.T) {
	var gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"name":"op1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Attach("eg1", "dev")
	if err != nil {
		t.Fatalf("Attach returned error: %v", err)
	}
	if !strings.Contains(string(resp), "op1") {
		t.Errorf("unexpected response: %s", resp)
	}
	if !strings.Contains(gotBody, `"environment":"dev"`) {
		t.Errorf("unexpected body: %s", gotBody)
	}
}

func TestUnitAttachError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Attach("eg1", "dev"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitDetach(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments/att1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"op2"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Detach("eg1", "att1")
	if err != nil {
		t.Fatalf("Detach returned error: %v", err)
	}
	if !strings.Contains(string(resp), "op2") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDetachError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments/att1", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Detach("eg1", "att1"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitListAttach(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"environmentGroupAttachments":[{"name":"att1","environment":"dev"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := ListAttach("eg1")
	if err != nil {
		t.Fatalf("ListAttach returned error: %v", err)
	}
	if !strings.Contains(string(resp), "att1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListAttachError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ListAttach("eg1"); err == nil {
		t.Fatal("expected error on 403, got nil")
	}
}

func TestUnitGetAttach(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments/att1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"name":"att1","environment":"dev"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetAttach("eg1", "att1")
	if err != nil {
		t.Fatalf("GetAttach returned error: %v", err)
	}
	if !strings.Contains(string(resp), "dev") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDetachEnvironment(t *testing.T) {
	var deleted bool
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"environmentGroupAttachments":[{"name":"att1","environment":"dev"},{"name":"att2","environment":"prod"}]}`))
	})
	mux.HandleFunc(egPath+"/eg1/attachments/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != egPath+"/eg1/attachments/att2" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		deleted = true
		_, _ = w.Write([]byte(`{"name":"op3"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := DetachEnvironment("eg1", "prod"); err != nil {
		t.Fatalf("DetachEnvironment returned error: %v", err)
	}
	if !deleted {
		t.Error("expected DELETE of att2")
	}
}

func TestUnitDetachEnvironmentNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"environmentGroupAttachments":[{"name":"att1","environment":"dev"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := DetachEnvironment("eg1", "prod"); err == nil {
		t.Fatal("expected error for unattached environment, got nil")
	}
}

func TestUnitDetachEnvironmentListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath+"/eg1/attachments", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := DetachEnvironment("eg1", "dev"); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestUnitImport(t *testing.T) {
	var names []string
	mux := http.NewServeMux()
	mux.HandleFunc(egPath, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		names = append(names, string(b))
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := filepath.Join(t.TempDir(), "eg.json")
	content := `{"environmentGroups":[{"name":"eg1","hostnames":["a.com"]},{"name":"eg2","hostnames":["b.com"]}]}`
	if err := os.WriteFile(f, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(f); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if len(names) != 2 {
		t.Errorf("got %d create calls, want 2", len(names))
	}
}

func TestUnitImportMissingFile(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())

	if err := Import(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestUnitImportCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(egPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"exists"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := filepath.Join(t.TempDir(), "eg.json")
	if err := os.WriteFile(f, []byte(`{"environmentGroups":[{"name":"eg1"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(f); err == nil {
		t.Fatal("expected error, got nil")
	}
}
