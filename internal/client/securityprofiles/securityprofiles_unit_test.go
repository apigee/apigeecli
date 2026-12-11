// Copyright 2024 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package securityprofiles

import (
	"internal/client/clienttest"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const spBase = "/v1/organizations/test-org/securityProfiles"

const profileJSON = `{"name":"p1","displayName":"p1","profileConfig":{"categories":[{"abuse":{}}]}}`

func TestUnitCreate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.URL.Query().Get("securityProfileId"); got != "p1" {
			t.Errorf("securityProfileId = %q, want p1", got)
		}
		_, _ = w.Write([]byte(profileJSON))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("p1", []byte(profileJSON))
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "p1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateInvalidJSON(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())

	if _, err := Create("p1", []byte(`not json`)); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestUnitCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"exists"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("p1", []byte(profileJSON)); err == nil {
		t.Fatal("expected error on 409, got nil")
	}
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/p1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(profileJSON))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("p1", "")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "p1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetRevision(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/p1@2", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"name":"p1","revisionId":"2"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("p1", "2")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), `"revisionId":"2"`) {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("missing", ""); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/p1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("p1"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		q := r.URL.Query()
		if q.Get("pageSize") != "10" || q.Get("pageToken") != "tok" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"securityProfiles":[{"name":"p1"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List(10, "tok")
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "p1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListNoPaging(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(-1, ""); err != nil {
		t.Fatalf("List returned error: %v", err)
	}
}

func TestUnitListRevisions(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/p1:listRevisions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"securityProfiles":[{"name":"p1","revisionId":"1"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := ListRevisions("p1")
	if err != nil {
		t.Fatalf("ListRevisions returned error: %v", err)
	}
	if !strings.Contains(string(resp), "revisionId") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitUpdate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/p1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s, want PATCH", r.Method)
		}
		if got := r.URL.Query().Get("updateMask"); got != "description,profileConfig" {
			t.Errorf("updateMask = %q", got)
		}
		_, _ = w.Write([]byte(profileJSON))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Update("p1", []byte(profileJSON)); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
}

func TestUnitUpdateInvalidJSON(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())

	if _, err := Update("p1", []byte(`not json`)); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestUnitAttach(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/p1/environments", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"name":"test-env"`) || !strings.Contains(string(b), `"securityProfileRevisionId":"3"`) {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"name":"test-env"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Attach("p1", "3"); err != nil {
		t.Fatalf("Attach returned error: %v", err)
	}
}

func TestUnitDetach(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/p1/environments/test-env", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Detach("p1"); err != nil {
		t.Fatalf("Detach returned error: %v", err)
	}
}

func TestUnitComputeMissingTimes(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())

	if _, err := Compute("p1", "", "", nil, -1, "", false); err == nil {
		t.Fatal("expected error when start/end time are missing")
	}
}

func TestUnitCompute(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/p1/environments/test-env:computeEnvironmentScores", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		for _, want := range []string{`"startTime":"s"`, `"endTime":"e"`, `"scorePath":"/abuse"`} {
			if !strings.Contains(string(b), want) {
				t.Errorf("body %s missing %s", b, want)
			}
		}
		_, _ = w.Write([]byte(`{"scores":[{"component":{"score":90}}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Compute("p1", "s", "e", []string{"/abuse"}, -1, "", false)
	if err != nil {
		t.Fatalf("Compute returned error: %v", err)
	}
	if !strings.Contains(string(resp), "90") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitComputeFullPaginates(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/p1/environments/test-env:computeEnvironmentScores", func(w http.ResponseWriter, r *http.Request) {
		calls++
		b, _ := io.ReadAll(r.Body)
		if calls == 1 {
			_, _ = w.Write([]byte(`{"scores":[{"component":{"score":10}}],"nextPageToken":"t2"}`))
			return
		}
		if !strings.Contains(string(b), `"pageToken":"t2"`) {
			t.Errorf("second call body missing page token: %s", b)
		}
		_, _ = w.Write([]byte(`{"scores":[{"component":{"score":20}}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Compute("p1", "s", "e", nil, -1, "", true)
	if err != nil {
		t.Fatalf("Compute returned error: %v", err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
	if !strings.Contains(string(resp), "10") || !strings.Contains(string(resp), "20") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitComputeError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Compute("p1", "s", "e", nil, -1, "", false); err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}

func TestUnitExport(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"securityProfiles":[` + profileJSON + `,{"name":"default","displayName":"default","profileConfig":{"categories":[]}}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	if err := Export(2, dir); err != nil {
		t.Fatalf("Export returned error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "p1.json")); err != nil {
		t.Errorf("expected p1.json to be written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "default.json")); err == nil {
		t.Error("default profile should not be exported")
	}
}

func TestUnitExportListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if err := Export(1, t.TempDir()); err == nil {
		t.Fatal("expected error when list fails")
	}
}

func TestUnitImport(t *testing.T) {
	var ids []string
	mux := http.NewServeMux()
	mux.HandleFunc(spBase, func(w http.ResponseWriter, r *http.Request) {
		ids = append(ids, r.URL.Query().Get("securityProfileId"))
		_, _ = w.Write([]byte(profileJSON))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p1@2.json"), []byte(profileJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ignored.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Import(1, dir); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if len(ids) != 1 || ids[0] != "p1" {
		t.Errorf("created ids = %v, want [p1]", ids)
	}
}

func TestUnitImportEmptyFolder(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())

	if err := Import(1, t.TempDir()); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
}

func TestUnitImportError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spBase, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"bad"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p1.json"), []byte(profileJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import(1, dir); err == nil {
		t.Fatal("expected error when create fails")
	}
}

func TestUnitGetSecurityProfileName(t *testing.T) {
	if got := getSecurityProfileName("/tmp/dir/my-profile@12.json"); got != "my-profile" {
		t.Errorf("name = %q, want my-profile", got)
	}
}
