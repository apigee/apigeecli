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

package res

import (
	"internal/client/clienttest"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const resBasePath = "/v1/organizations/test-org/environments/test-env/resourcefiles"

// chdir changes into dir for the duration of the test (t.Chdir needs go1.24).
func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

func TestUnitCreate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(resBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.URL.Query().Get("type"); got != "js" {
			t.Errorf("type = %q, want js", got)
		}
		if got := r.URL.Query().Get("name"); got != "test.js" {
			t.Errorf("name = %q, want test.js", got)
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "multipart/form-data") {
			t.Errorf("content-type = %q", ct)
		}
		_, _ = w.Write([]byte(`{"name":"test.js","type":"js"}`))
	})
	clienttest.SetupMockClient(t, mux)

	file := filepath.Join(t.TempDir(), "test.js")
	if err := os.WriteFile(file, []byte("var x = 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, err := Create("test.js", file, "js")
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "test.js") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateInvalidType(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s", r.URL)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("x", "x", "bogus"); err == nil {
		t.Fatal("expected error for invalid resource type")
	}
}

func TestUnitCreateMissingFile(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s", r.URL)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("x", filepath.Join(t.TempDir(), "missing.js"), "js"); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestUnitCreateServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(resBasePath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"exists"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	file := filepath.Join(t.TempDir(), "test.js")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create("test.js", file, "js"); err == nil {
		t.Fatal("expected error on 409")
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(resBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != resBasePath+"/js/test.js" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"test.js"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Delete("test.js", "js")
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	if !strings.Contains(string(resp), "test.js") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDeleteInvalidType(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if _, err := Delete("x", "bogus"); err == nil {
		t.Fatal("expected error for invalid resource type")
	}
}

func TestUnitDeleteNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("missing", "js"); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(resBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != resBasePath+"/js/test.js" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		_, _ = w.Write([]byte("var x = 1;"))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	chdir(t, dir)
	if err := Get("test.js", "js"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "test.js"))
	if err != nil {
		t.Fatalf("downloaded file missing: %v", err)
	}
	if string(got) != "var x = 1;" {
		t.Errorf("file content = %q", got)
	}
}

func TestUnitGetInvalidType(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if err := Get("x", "bogus"); err == nil {
		t.Fatal("expected error for invalid resource type")
	}
}

func TestUnitGetNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	chdir(t, t.TempDir())
	if err := Get("missing.js", "js"); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitUpdate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(resBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.URL.Path != resBasePath+"/js/test.js" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	file := filepath.Join(t.TempDir(), "test.js")
	if err := os.WriteFile(file, []byte("var y = 2;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Update("test.js", file, "js"); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
}

func TestUnitUpdateInvalidType(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if err := Update("x", "x", "bogus"); err == nil {
		t.Fatal("expected error for invalid resource type")
	}
}

func TestUnitUpdateServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	clienttest.SetupMockClient(t, mux)

	file := filepath.Join(t.TempDir(), "test.js")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Update("test.js", file, "js"); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(resBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if got := r.URL.Query().Get("type"); got != "" {
			t.Errorf("type = %q, want empty", got)
		}
		_, _ = w.Write([]byte(`{"resourceFile":[{"name":"a.js","type":"js"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List("")
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "a.js") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListWithType(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(resBasePath, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("type"); got != "java" {
			t.Errorf("type = %q, want java", got)
		}
		_, _ = w.Write([]byte(`{"resourceFile":[]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List("java"); err != nil {
		t.Fatalf("List returned error: %v", err)
	}
}

func TestUnitListInvalidType(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if _, err := List("bogus"); err == nil {
		t.Fatal("expected error for invalid resource type")
	}
}

func TestUnitListServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(""); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitValidate(t *testing.T) {
	for _, typ := range GetValidResourceTypes() {
		if !validate(typ) {
			t.Errorf("validate(%q) = false, want true", typ)
		}
	}
	for _, typ := range []string{"", "JS", "exe"} {
		if validate(typ) {
			t.Errorf("validate(%q) = true, want false", typ)
		}
	}
}

func TestUnitGetValidResourceTypes(t *testing.T) {
	types := GetValidResourceTypes()
	if len(types) == 0 {
		t.Fatal("no valid resource types")
	}
	found := false
	for _, typ := range types {
		if typ == "oas" {
			found = true
		}
	}
	if !found {
		t.Errorf("oas missing from %v", types)
	}
}
