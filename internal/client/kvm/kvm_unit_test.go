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

package kvm

import (
	"encoding/json"
	"internal/apiclient"
	"internal/client/clienttest"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// kvmScopes lists the path prefix used for each KVM scope.
var kvmScopes = []struct {
	name      string
	env       string
	proxyName string
	wantBase  string
}{
	{"environment", "test-env", "", "/v1/organizations/test-org/environments/test-env/keyvaluemaps"},
	{"proxy", "", "my-proxy", "/v1/organizations/test-org/apis/my-proxy/keyvaluemaps"},
	{"organization", "", "", "/v1/organizations/test-org/keyvaluemaps"},
}

// useEnv sets the global env for a test and restores it on cleanup.
func useEnv(t *testing.T, env string) {
	t.Helper()
	orig := apiclient.GetApigeeEnv()
	apiclient.SetApigeeEnv(env)
	t.Cleanup(func() { apiclient.SetApigeeEnv(orig) })
}

func TestUnitKvmCreate(t *testing.T) {
	for _, sc := range kvmScopes {
		for _, encrypted := range []bool{false, true} {
			name := sc.name
			if encrypted {
				name += "/encrypted"
			}
			t.Run(name, func(t *testing.T) {
				var gotMethod, gotPath string
				var gotBody map[string]any
				mux := http.NewServeMux()
				mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
					gotMethod, gotPath = r.Method, r.URL.Path
					b, _ := io.ReadAll(r.Body)
					_ = json.Unmarshal(b, &gotBody)
					_, _ = w.Write([]byte(`{"name":"my-kvm"}`))
				})
				clienttest.SetupMockClient(t, mux)
				useEnv(t, sc.env)

				resp, err := Create(sc.proxyName, "my-kvm", encrypted)
				if err != nil {
					t.Fatalf("Create returned error: %v", err)
				}
				if gotMethod != http.MethodPost {
					t.Errorf("method = %q, want POST", gotMethod)
				}
				if gotPath != sc.wantBase {
					t.Errorf("path = %q, want %q", gotPath, sc.wantBase)
				}
				if gotBody["name"] != "my-kvm" {
					t.Errorf("body name = %v, want my-kvm", gotBody["name"])
				}
				enc, present := gotBody["encrypted"]
				if encrypted && enc != true {
					t.Errorf("body encrypted = %v, want true", enc)
				}
				if !encrypted && present {
					t.Errorf("body should omit encrypted, got %v", enc)
				}
				if !strings.Contains(string(resp), "my-kvm") {
					t.Errorf("unexpected response: %s", resp)
				}
			})
		}
	}
}

func TestUnitKvmDelete(t *testing.T) {
	for _, sc := range kvmScopes {
		t.Run(sc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				_, _ = w.Write([]byte(`{"name":"my-kvm"}`))
			})
			clienttest.SetupMockClient(t, mux)
			useEnv(t, sc.env)

			if _, err := Delete(sc.proxyName, "my-kvm"); err != nil {
				t.Fatalf("Delete returned error: %v", err)
			}
			if gotMethod != http.MethodDelete {
				t.Errorf("method = %q, want DELETE", gotMethod)
			}
			if want := sc.wantBase + "/my-kvm"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
		})
	}
}

func TestUnitKvmList(t *testing.T) {
	for _, sc := range kvmScopes {
		t.Run(sc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				_, _ = w.Write([]byte(`["kvm1","kvm2"]`))
			})
			clienttest.SetupMockClient(t, mux)
			useEnv(t, sc.env)

			resp, err := List(sc.proxyName)
			if err != nil {
				t.Fatalf("List returned error: %v", err)
			}
			if gotMethod != http.MethodGet {
				t.Errorf("method = %q, want GET", gotMethod)
			}
			if gotPath != sc.wantBase {
				t.Errorf("path = %q, want %q", gotPath, sc.wantBase)
			}
			if !strings.Contains(string(resp), "kvm1") {
				t.Errorf("unexpected response: %s", resp)
			}
		})
	}
}

func TestUnitKvmCreateServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"code":409}}`, http.StatusConflict)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("", "dup", false); err == nil {
		t.Fatal("expected error for HTTP 409, got nil")
	}
}

func TestUnitKvmCreateEntry(t *testing.T) {
	for _, sc := range kvmScopes {
		t.Run(sc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			var gotBody map[string]any
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				b, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(b, &gotBody)
				_, _ = w.Write([]byte(`{"name":"k1","value":"v1"}`))
			})
			clienttest.SetupMockClient(t, mux)
			useEnv(t, sc.env)

			if _, err := CreateEntry(sc.proxyName, "my-kvm", "k1", "v1", false); err != nil {
				t.Fatalf("CreateEntry returned error: %v", err)
			}
			if gotMethod != http.MethodPost {
				t.Errorf("method = %q, want POST", gotMethod)
			}
			if want := sc.wantBase + "/my-kvm/entries"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if gotBody["name"] != "k1" || gotBody["value"] != "v1" {
				t.Errorf("unexpected body: %v", gotBody)
			}
		})
	}
}

func TestUnitKvmCreateEntryStringyfied(t *testing.T) {
	var gotBody map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := CreateEntry("", "my-kvm", "k1", `{"a":1}`, true); err != nil {
		t.Fatalf("CreateEntry returned error: %v", err)
	}
	m, ok := gotBody["value"].(map[string]any)
	if !ok || m["a"] != float64(1) {
		t.Errorf("value = %v, want embedded JSON object", gotBody["value"])
	}
}

func TestUnitKvmCreateEntryInvalidJSON(t *testing.T) {
	called := false
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		called = true
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := CreateEntry("", "my-kvm", "k1", `{bad`, true); err == nil {
		t.Fatal("expected error for invalid JSON value")
	}
	if called {
		t.Error("server should not be called for invalid payload")
	}
}

func TestUnitKvmUpdateEntry(t *testing.T) {
	for _, sc := range kvmScopes {
		t.Run(sc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			var gotBody map[string]any
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				b, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(b, &gotBody)
				_, _ = w.Write([]byte(`{"name":"k1","value":"v2"}`))
			})
			clienttest.SetupMockClient(t, mux)
			useEnv(t, sc.env)

			if _, err := UpdateEntry(sc.proxyName, "my-kvm", "k1", "v2", false); err != nil {
				t.Fatalf("UpdateEntry returned error: %v", err)
			}
			if gotMethod != http.MethodPut {
				t.Errorf("method = %q, want PUT", gotMethod)
			}
			if want := sc.wantBase + "/my-kvm/entries/k1"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if gotBody["value"] != "v2" {
				t.Errorf("body value = %v, want v2", gotBody["value"])
			}
		})
	}
}

func TestUnitKvmUpdateEntryInvalidJSON(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if _, err := UpdateEntry("", "my-kvm", "k1", `{bad`, true); err == nil {
		t.Fatal("expected error for invalid JSON value")
	}
}

func TestUnitKvmDeleteEntry(t *testing.T) {
	for _, sc := range kvmScopes {
		t.Run(sc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				_, _ = w.Write([]byte(`{"name":"k1"}`))
			})
			clienttest.SetupMockClient(t, mux)
			useEnv(t, sc.env)

			if _, err := DeleteEntry(sc.proxyName, "my-kvm", "k1"); err != nil {
				t.Fatalf("DeleteEntry returned error: %v", err)
			}
			if gotMethod != http.MethodDelete {
				t.Errorf("method = %q, want DELETE", gotMethod)
			}
			if want := sc.wantBase + "/my-kvm/entries/k1"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
		})
	}
}

func TestUnitKvmGetEntry(t *testing.T) {
	for _, sc := range kvmScopes {
		t.Run(sc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				_, _ = w.Write([]byte(`{"name":"k1","value":"v1"}`))
			})
			clienttest.SetupMockClient(t, mux)
			useEnv(t, sc.env)

			resp, err := GetEntry(sc.proxyName, "my-kvm", "k1")
			if err != nil {
				t.Fatalf("GetEntry returned error: %v", err)
			}
			if gotMethod != http.MethodGet {
				t.Errorf("method = %q, want GET", gotMethod)
			}
			if want := sc.wantBase + "/my-kvm/entries/k1"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if !strings.Contains(string(resp), "v1") {
				t.Errorf("unexpected response: %s", resp)
			}
		})
	}
}

func TestUnitKvmListEntries(t *testing.T) {
	for _, sc := range kvmScopes {
		t.Run(sc.name, func(t *testing.T) {
			var gotPath string
			var gotQuery map[string][]string
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotQuery = r.URL.Query()
				_, _ = w.Write([]byte(`{"keyValueEntries":[{"name":"k1","value":"v1"}]}`))
			})
			clienttest.SetupMockClient(t, mux)
			useEnv(t, sc.env)

			resp, err := ListEntries(sc.proxyName, "my-kvm", 10, "tok")
			if err != nil {
				t.Fatalf("ListEntries returned error: %v", err)
			}
			if want := sc.wantBase + "/my-kvm/entries"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if gotQuery["page_size"][0] != "10" || gotQuery["page_token"][0] != "tok" {
				t.Errorf("unexpected query: %v", gotQuery)
			}
			if !strings.Contains(string(resp), "k1") {
				t.Errorf("unexpected response: %s", resp)
			}
		})
	}
}

func TestUnitKvmListEntriesNoPaging(t *testing.T) {
	var gotRawQuery string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		gotRawQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ListEntries("", "my-kvm", -1, ""); err != nil {
		t.Fatalf("ListEntries returned error: %v", err)
	}
	if gotRawQuery != "" {
		t.Errorf("query = %q, want empty", gotRawQuery)
	}
}

func TestUnitKvmListEntriesServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"code":404}}`, http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ListEntries("", "missing", -1, ""); err == nil {
		t.Fatal("expected error for HTTP 404")
	}
}

func TestUnitKvmExportEntriesPaged(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("page_token") == "" {
			_, _ = w.Write([]byte(`{"keyValueEntries":[{"name":"a","value":"1"}],"nextPageToken":"p2"}`))
			return
		}
		// An explicit empty token is needed: ExportEntries re-unmarshals into
		// the same struct, so an omitted nextPageToken would keep the old value.
		_, _ = w.Write([]byte(`{"keyValueEntries":[{"name":"b","value":"2"}],"nextPageToken":""}`))
	})
	clienttest.SetupMockClient(t, mux)

	payload, err := ExportEntries("", "my-kvm")
	if err != nil {
		t.Fatalf("ExportEntries returned error: %v", err)
	}
	if len(payload) != 2 || calls != 2 {
		t.Errorf("got %d batches / %d calls, want 2 / 2", len(payload), calls)
	}
}

func TestUnitKvmExportEntriesErrors(t *testing.T) {
	t.Run("server error", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, `{}`, http.StatusInternalServerError)
		})
		clienttest.SetupMockClient(t, mux)
		if _, err := ExportEntries("", "my-kvm"); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		})
		clienttest.SetupMockClient(t, mux)
		if _, err := ExportEntries("", "my-kvm"); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestUnitKvmImportEntries(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "kvm.json")
	data := `{"keyValueEntries":[{"name":"a","value":"1"},{"name":"b","value":"\"two\""}]}`
	if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var posts, puts int
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			// entry "a" exists (update path), "b" does not (create path)
			if strings.HasSuffix(r.URL.Path, "/entries/a") {
				_, _ = w.Write([]byte(`{"name":"a"}`))
				return
			}
			http.Error(w, `{}`, http.StatusNotFound)
		case http.MethodPost:
			posts++
			_, _ = w.Write([]byte(`{}`))
		case http.MethodPut:
			puts++
			_, _ = w.Write([]byte(`{}`))
		}
	})
	clienttest.SetupMockClient(t, mux)

	if err := ImportEntries("", "my-kvm", 2, file); err != nil {
		t.Fatalf("ImportEntries returned error: %v", err)
	}
	if posts != 1 || puts != 1 {
		t.Errorf("posts=%d puts=%d, want 1 and 1", posts, puts)
	}
}

func TestUnitKvmImportEntriesServerError(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "kvm.json")
	if err := os.WriteFile(file, []byte(`{"keyValueEntries":[{"name":"a","value":"1"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{}`, http.StatusInternalServerError)
	})
	clienttest.SetupMockClient(t, mux)

	if err := ImportEntries("", "my-kvm", 1, file); err == nil {
		t.Fatal("expected error from failed create")
	}
}

func TestUnitKvmImportEntriesFileErrors(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if err := ImportEntries("", "my-kvm", 1, "/nonexistent/kvm.json"); err == nil {
		t.Fatal("expected error for missing file")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`nope`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ImportEntries("", "my-kvm", 1, bad); err == nil {
		t.Fatal("expected error for invalid JSON file")
	}
}
