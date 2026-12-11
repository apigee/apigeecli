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

package datacollectors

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

const dcPath = "/v1/organizations/test-org/datacollectors"

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dcPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != dcPath+"/dc1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"dc1","type":"STRING"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("dc1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), `"dc1"`) {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dcPath+"/", func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc(dcPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"dataCollectors":[{"name":"dc1"},{"name":"dc2"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "dc1") || !strings.Contains(string(resp), "dc2") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dcPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != dcPath+"/dc1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("dc1"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
}

func TestUnitDeleteError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dcPath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("dc1"); err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}

func TestUnitCreate(t *testing.T) {
	var gotBody map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc(dcPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{"name":"dc1","type":"STRING"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("dc1", "my desc", "STRING")
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "dc1") {
		t.Errorf("unexpected response: %s", resp)
	}
	if gotBody["name"] != "dc1" || gotBody["description"] != "my desc" || gotBody["type"] != "STRING" {
		t.Errorf("unexpected body: %v", gotBody)
	}
}

func TestUnitCreateNoDescription(t *testing.T) {
	var gotBody map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc(dcPath, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("dc1", "", "INTEGER"); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if _, present := gotBody["description"]; present {
		t.Errorf("description should be omitted, got %v", gotBody["description"])
	}
	if gotBody["type"] != "INTEGER" {
		t.Errorf("type = %v, want INTEGER", gotBody["type"])
	}
}

func TestUnitCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dcPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("dc1", "", "STRING"); err == nil {
		t.Fatal("expected error on 409")
	}
}

func writeDCFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "dc.json")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUnitImport(t *testing.T) {
	var names []string
	mux := http.NewServeMux()
	mux.HandleFunc(dcPath, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		names = append(names, body["name"].(string))
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	file := writeDCFile(t, `{"dataCollectors":[{"name":"dc1","type":"STRING"},{"name":"dc2","type":"INTEGER","description":"d"}]}`)
	if err := Import(file); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if len(names) != 2 || names[0] != "dc1" || names[1] != "dc2" {
		t.Errorf("created %v, want [dc1 dc2]", names)
	}
}

func TestUnitImportEmpty(t *testing.T) {
	called := false
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { called = true })
	clienttest.SetupMockClient(t, mux)

	if err := Import(writeDCFile(t, `{}`)); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if called {
		t.Error("no request expected for empty file")
	}
}

func TestUnitImportErrors(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dcPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if err := Import("/nonexistent/dc.json"); err == nil {
		t.Fatal("expected error for missing file")
	}
	if err := Import(writeDCFile(t, `nope`)); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if err := Import(writeDCFile(t, `{"dataCollectors":[{"name":"dc1","type":"STRING"}]}`)); err == nil {
		t.Fatal("expected error from failed create")
	}
}
