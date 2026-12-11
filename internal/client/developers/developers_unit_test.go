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

package developers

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

const devsBasePath = "/v1/organizations/test-org/developers"

func TestUnitCreateDeveloper(t *testing.T) {
	var gotBody map[string]interface{}
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"email":"a@example.com","firstName":"A","lastName":"B","userName":"ab"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("a@example.com", "A", "B", "ab", map[string]string{"k": "v"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	var d Appdeveloper
	if err := json.Unmarshal(resp, &d); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if d.EMail != "a@example.com" || d.Username != "ab" {
		t.Errorf("unexpected developer: %+v", d)
	}
	if gotBody["email"] != "a@example.com" || gotBody["firstName"] != "A" ||
		gotBody["lastName"] != "B" || gotBody["userName"] != "ab" {
		t.Errorf("unexpected request body: %v", gotBody)
	}
	attrs, ok := gotBody["attributes"].([]interface{})
	if !ok || len(attrs) != 1 {
		t.Fatalf("expected one attribute, got %v", gotBody["attributes"])
	}
	attr := attrs[0].(map[string]interface{})
	if attr["name"] != "k" || attr["value"] != "v" {
		t.Errorf("unexpected attribute: %v", attr)
	}
}

func TestUnitCreateDeveloperError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"already exists"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("a@example.com", "A", "B", "ab", nil); err == nil {
		t.Fatal("expected error on 409, got nil")
	}
}

func TestUnitGetDeveloper(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		// The client escapes "@" in u.Path, so the server sees a literal "%40".
		if r.URL.Path != devsBasePath+"/a%40example.com" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"email":"a@example.com","developerId":"dev-123"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("a@example.com")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	var d Appdeveloper
	if err := json.Unmarshal(resp, &d); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if d.EMail != "a@example.com" || d.DeveloperId != "dev-123" {
		t.Errorf("unexpected developer: %+v", d)
	}
}

func TestUnitGetDeveloperNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("missing@example.com"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitListDevelopers(t *testing.T) {
	var gotQuery map[string][]string
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`{"developer":[{"email":"a@example.com"},{"email":"b@example.com"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List(10, true, "", "start@example.com", "", false)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	var devs Appdevelopers
	if err := json.Unmarshal(resp, &devs); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if len(devs.Developer) != 2 || devs.Developer[1].EMail != "b@example.com" {
		t.Errorf("unexpected developers: %+v", devs)
	}
	for k, want := range map[string]string{"expand": "true", "count": "10", "startKey": "start@example.com"} {
		if got := gotQuery[k]; len(got) != 1 || got[0] != want {
			t.Errorf("query %s = %v, want %s", k, got, want)
		}
	}
}

func TestUnitListDevelopersNoCount(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("count") != "" {
			t.Errorf("count should be unset, got %q", q.Get("count"))
		}
		if q.Get("expand") != "false" {
			t.Errorf("expand = %q, want false", q.Get("expand"))
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(-1, false, "", "", "", false); err != nil {
		t.Fatalf("List returned error: %v", err)
	}
}

func TestUnitDeleteDeveloper(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/a%40example.com") {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"email":"a@example.com"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Delete("a@example.com")
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	if !strings.Contains(string(resp), "a@example.com") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDeleteDeveloperError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("a@example.com"); err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}

func TestUnitCreateDeveloperNoAttrs(t *testing.T) {
	var gotBody map[string]interface{}
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("a@example.com", "", "", "", nil); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if _, present := gotBody["attributes"]; present {
		t.Errorf("attributes should be omitted, got %v", gotBody["attributes"])
	}
	// Fields have no omitempty, so empty names must still be sent.
	for _, k := range []string{"email", "firstName", "lastName", "userName"} {
		if _, present := gotBody[k]; !present {
			t.Errorf("body missing key %q: %v", k, gotBody)
		}
	}
}

func TestUnitUpdateDeveloper(t *testing.T) {
	var gotPut map[string]interface{}
	var statusAction, statusContentType string
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"email":"a@example.com","firstName":"Old","lastName":"Name","userName":"old","status":"active"}`))
		case http.MethodPost:
			statusAction = r.URL.Query().Get("action")
			statusContentType = r.Header.Get("Content-Type")
			_, _ = w.Write([]byte(`{}`))
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &gotPut)
			_, _ = w.Write([]byte(`{"email":"a@example.com"}`))
		}
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Update("a@example.com", "New", "", "newuser", "inactive", map[string]string{"k": "v"})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if !strings.Contains(string(resp), "a@example.com") {
		t.Errorf("unexpected response: %s", resp)
	}
	if gotPut["firstName"] != "New" {
		t.Errorf("firstName = %v, want New", gotPut["firstName"])
	}
	if gotPut["lastName"] != "Name" {
		t.Errorf("lastName = %v, want Name (unchanged)", gotPut["lastName"])
	}
	if gotPut["userName"] != "newuser" {
		t.Errorf("userName = %v, want newuser", gotPut["userName"])
	}
	attrs, ok := gotPut["attributes"].([]interface{})
	if !ok || len(attrs) != 1 {
		t.Errorf("attributes = %v, want one entry", gotPut["attributes"])
	}
	if statusAction != "inactive" {
		t.Errorf("status action = %q, want inactive", statusAction)
	}
	if statusContentType != "application/octet-stream" {
		t.Errorf("status content-type = %q", statusContentType)
	}
}

func TestUnitUpdateDeveloperNoStatus(t *testing.T) {
	posts := 0
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"email":"a@example.com"}`))
		case http.MethodPost:
			posts++
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Update("a@example.com", "", "", "", "", nil); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if posts != 0 {
		t.Errorf("status POST called %d times, want 0", posts)
	}
}

func TestUnitUpdateDeveloperErrors(t *testing.T) {
	t.Run("get fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404}}`))
		})
		clienttest.SetupMockClient(t, mux)
		if _, err := Update("a@example.com", "A", "", "", "", nil); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("bad get json", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		})
		clienttest.SetupMockClient(t, mux)
		if _, err := Update("a@example.com", "A", "", "", "", nil); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("status fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{"email":"a@example.com"}`))
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":400}}`))
		})
		clienttest.SetupMockClient(t, mux)
		if _, err := Update("a@example.com", "", "", "", "bogus", nil); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestUnitGetDeveloperId(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"email":"a@example.com","developerId":"dev-123"}`))
	})
	clienttest.SetupMockClient(t, mux)

	id, err := GetDeveloperId("a@example.com")
	if err != nil {
		t.Fatalf("GetDeveloperId returned error: %v", err)
	}
	if id != "dev-123" {
		t.Errorf("id = %q, want dev-123", id)
	}
}

func TestUnitGetDeveloperIdErrors(t *testing.T) {
	t.Run("http error", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404}}`))
		})
		clienttest.SetupMockClient(t, mux)
		if _, err := GetDeveloperId("a@example.com"); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		})
		clienttest.SetupMockClient(t, mux)
		if _, err := GetDeveloperId("a@example.com"); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestUnitGetApps(t *testing.T) {
	for _, expand := range []bool{false, true} {
		var gotPath, gotExpand string
		mux := http.NewServeMux()
		mux.HandleFunc(devsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotExpand = r.URL.Query().Get("expand")
			_, _ = w.Write([]byte(`{"app":[]}`))
		})
		clienttest.SetupMockClient(t, mux)

		if _, err := GetApps("dev1", expand); err != nil {
			t.Fatalf("GetApps(expand=%v) returned error: %v", expand, err)
		}
		if gotPath != devsBasePath+"/dev1/apps" {
			t.Errorf("path = %s", gotPath)
		}
		wantExpand := ""
		if expand {
			wantExpand = "true"
		}
		if gotExpand != wantExpand {
			t.Errorf("expand = %q, want %q", gotExpand, wantExpand)
		}
	}
}

func TestUnitExportSinglePage(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("expand") != "true" {
			t.Errorf("expand = %q, want true", r.URL.Query().Get("expand"))
		}
		_, _ = w.Write([]byte(`{"developer":[{"email":"a@example.com"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Export()
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}
	var devs Appdevelopers
	if err := json.Unmarshal(resp, &devs); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if len(devs.Developer) != 1 || devs.Developer[0].EMail != "a@example.com" {
		t.Errorf("unexpected developers: %+v", devs)
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
}

func TestUnitExportPaged(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("startKey") {
		case "":
			_, _ = w.Write([]byte(`{"developer":[{"email":"a@example.com"},{"email":"b@example.com"}]}`))
		case "b@example.com":
			// Page that only repeats the start key ends the loop.
			_, _ = w.Write([]byte(`{"developer":[{"email":"b@example.com"}]}`))
		default:
			t.Errorf("unexpected startKey %q", r.URL.Query().Get("startKey"))
			_, _ = w.Write([]byte(`{}`))
		}
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Export()
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}
	var devs Appdevelopers
	if err := json.Unmarshal(resp, &devs); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if len(devs.Developer) != 2 {
		t.Errorf("got %d developers, want 2", len(devs.Developer))
	}
}

func TestUnitExportEmpty(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Export(); err != nil {
		t.Fatalf("Export returned error: %v", err)
	}
}

func TestUnitExportErrors(t *testing.T) {
	t.Run("http error", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"code":500}}`))
		})
		clienttest.SetupMockClient(t, mux)
		if _, err := Export(); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("bad json", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		})
		clienttest.SetupMockClient(t, mux)
		if _, err := Export(); err == nil {
			t.Fatal("expected error")
		}
	})
}

func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "devs.json")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUnitImport(t *testing.T) {
	file := writeTempFile(t, `{"developer":[
		{"email":"a@example.com","firstName":"A","lastName":"A","userName":"a"},
		{"email":"b@example.com","firstName":"B","lastName":"B","userName":"b"},
		{"email":"c@example.com","firstName":"C","lastName":"C","userName":"c"}]}`)

	var mu sync.Mutex
	got := map[string]bool{}
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		var d Appdeveloper
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &d)
		mu.Lock()
		got[d.EMail] = true
		mu.Unlock()
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if err := Import(2, file); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if len(got) != 3 {
		t.Errorf("imported %v, want 3 developers", got)
	}
}

func TestUnitImportServerError(t *testing.T) {
	file := writeTempFile(t, `{"developer":[{"email":"a@example.com"}]}`)
	mux := http.NewServeMux()
	mux.HandleFunc(devsBasePath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if err := Import(1, file); err == nil {
		t.Fatal("expected error from failed create")
	}
}

func TestUnitImportFileErrors(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if err := Import(1, "/nonexistent/devs.json"); err == nil {
		t.Fatal("expected error for missing file")
	}
	if err := Import(1, writeTempFile(t, `nope`)); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestUnitReadDevelopersFile(t *testing.T) {
	devs, err := ReadDevelopersFile(writeTempFile(t, `{"developer":[{"email":"a@example.com","attributes":[{"name":"k","value":"v"}]}]}`))
	if err != nil {
		t.Fatalf("ReadDevelopersFile returned error: %v", err)
	}
	if len(devs.Developer) != 1 || devs.Developer[0].Attributes[0].Name != "k" {
		t.Errorf("unexpected result: %+v", devs)
	}
}
