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

package sharedflows

import (
	"archive/zip"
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

func TestUnitSharedflowsGet(t *testing.T) {
	tests := []struct {
		name     string
		revision int
		wantPath string
	}{
		{"no revision", -1, "/v1/organizations/test-org/sharedflows/my-sf"},
		{"with revision", 3, "/v1/organizations/test-org/sharedflows/my-sf/revisions/3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				_, _ = w.Write([]byte(`{"name":"my-sf"}`))
			})
			clienttest.SetupMockClient(t, mux)

			resp, err := Get("my-sf", tc.revision)
			if err != nil {
				t.Fatalf("Get returned error: %v", err)
			}
			if gotMethod != http.MethodGet {
				t.Errorf("method = %q, want GET", gotMethod)
			}
			if gotPath != tc.wantPath {
				t.Errorf("path = %q, want %q", gotPath, tc.wantPath)
			}
			if !strings.Contains(string(resp), "my-sf") {
				t.Errorf("unexpected response: %s", resp)
			}
		})
	}
}

func TestUnitSharedflowsGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"code":404}}`, http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("missing", -1); err == nil {
		t.Fatal("expected error for HTTP 404, got nil")
	}
}

func TestUnitSharedflowsList(t *testing.T) {
	tests := []struct {
		name             string
		includeRevisions bool
		space            string
		wantQuery        map[string]string
		absentKeys       []string
	}{
		{"defaults", false, "", nil, []string{"includeRevisions", "space"}},
		{"revisions and space", true, "my-space", map[string]string{"includeRevisions": "true", "space": "my-space"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			var gotQuery map[string][]string
			mux := http.NewServeMux()
			mux.HandleFunc("/v1/organizations/test-org/sharedflows", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.Query()
				_, _ = w.Write([]byte(`{"sharedFlows":[{"name":"sf1"}]}`))
			})
			clienttest.SetupMockClient(t, mux)

			resp, err := List(tc.includeRevisions, tc.space)
			if err != nil {
				t.Fatalf("List returned error: %v", err)
			}
			if gotMethod != http.MethodGet {
				t.Errorf("method = %q, want GET", gotMethod)
			}
			if gotPath != "/v1/organizations/test-org/sharedflows" {
				t.Errorf("path = %q", gotPath)
			}
			for k, v := range tc.wantQuery {
				if got := gotQuery[k]; len(got) != 1 || got[0] != v {
					t.Errorf("query %q = %v, want %q", k, got, v)
				}
			}
			for _, k := range tc.absentKeys {
				if _, ok := gotQuery[k]; ok {
					t.Errorf("query %q should be absent", k)
				}
			}
			if !strings.Contains(string(resp), "sf1") {
				t.Errorf("unexpected response: %s", resp)
			}
		})
	}
}

func TestUnitSharedflowsDelete(t *testing.T) {
	tests := []struct {
		name     string
		revision int
		wantPath string
	}{
		{"no revision", -1, "/v1/organizations/test-org/sharedflows/my-sf"},
		{"with revision", 2, "/v1/organizations/test-org/sharedflows/my-sf/revisions/2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				_, _ = w.Write([]byte(`{"name":"my-sf"}`))
			})
			clienttest.SetupMockClient(t, mux)

			if _, err := Delete("my-sf", tc.revision); err != nil {
				t.Fatalf("Delete returned error: %v", err)
			}
			if gotMethod != http.MethodDelete {
				t.Errorf("method = %q, want DELETE", gotMethod)
			}
			if gotPath != tc.wantPath {
				t.Errorf("path = %q, want %q", gotPath, tc.wantPath)
			}
		})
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

const (
	sfBasePath  = "/v1/organizations/test-org/sharedflows"
	sfEnvPath   = "/v1/organizations/test-org/environments/test-env"
	errorBody   = `{"error":{"code":500,"message":"boom"}}`
	notFoundErr = `{"error":{"code":404,"message":"not found"}}`
)

func writeTestBundle(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("sharedflowbundle/sf.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("<SharedFlowBundle/>"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return p
}

func TestUnitSharedflowsCreateNoBundle(t *testing.T) {
	rec := newRecorder(200, `{"name":"sf1"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Create("sf1", "", ""); err != nil {
		t.Fatalf("Create error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != sfBasePath {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	if got.Body != `{"name":"sf1"}` {
		t.Errorf("body = %s", got.Body)
	}
}

func TestUnitSharedflowsCreateError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(409, errorBody))
	if _, err := Create("sf1", "", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitSharedflowsCreateWithBundle(t *testing.T) {
	rec := newRecorder(200, `{"name":"mysf"}`)
	clienttest.SetupMockClient(t, rec)
	bundle := writeTestBundle(t, t.TempDir(), "mysf.zip")
	if _, err := Create("", bundle, "sp1"); err != nil {
		t.Fatalf("Create error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != sfBasePath {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	for _, w := range []string{"name=mysf", "action=import", "space=sp1"} {
		if !strings.Contains(got.Query, w) {
			t.Errorf("query %q missing %q", got.Query, w)
		}
	}
}

func TestUnitSharedflowsCreateBadBundle(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Create("sf", filepath.Join(t.TempDir(), "x.txt"), ""); err == nil {
		t.Error("expected error for non-zip")
	}
	if rec.count() != 0 {
		t.Errorf("no requests expected, got %d", rec.count())
	}
}

func TestUnitSharedflowsGetHighestSfRevision(t *testing.T) {
	rec := newRecorder(200, `{"name":"sf","revision":["1","4","2"]}`)
	clienttest.SetupMockClient(t, rec)
	v, err := GetHighestSfRevision("sf")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v != 4 {
		t.Errorf("version = %d, want 4", v)
	}
	if rec.last().Path != sfBasePath+"/sf" {
		t.Errorf("path = %s", rec.last().Path)
	}
}

func TestUnitSharedflowsGetHighestSfRevisionErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(404, notFoundErr))
	if v, err := GetHighestSfRevision("sf"); err == nil || v != -1 {
		t.Errorf("v=%d err=%v", v, err)
	}
	clienttest.SetupMockClient(t, newRecorder(200, `bad json`))
	if v, err := GetHighestSfRevision("sf"); err == nil || v != -1 {
		t.Errorf("v=%d err=%v", v, err)
	}
}

func TestUnitSharedflowsMove(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Move("sf", "space1"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != sfBasePath+"/sf/:move" || got.Query != "space=space1" {
		t.Errorf("got %s %s ?%s", got.Method, got.Path, got.Query)
	}
}

func TestUnitSharedflowsListEnvDeployments(t *testing.T) {
	rec := newRecorder(200, `{"deployments":[]}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListEnvDeployments(); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != sfEnvPath+"/deployments" || got.Query != "sharedFlows=true" {
		t.Errorf("got %s %s ?%s", got.Method, got.Path, got.Query)
	}
}

func TestUnitSharedflowsNoEnv(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	apiclient.SetApigeeEnv("")
	if _, err := ListEnvDeployments(); err == nil {
		t.Error("ListEnvDeployments: expected env error")
	}
	if _, err := ListRevisionDeployments("sf", 1); err == nil {
		t.Error("ListRevisionDeployments: expected env error")
	}
	if rec.count() != 0 {
		t.Errorf("no requests expected, got %d", rec.count())
	}
}

func TestUnitSharedflowsListDeploymentFunctions(t *testing.T) {
	tests := []struct {
		name     string
		call     func() ([]byte, error)
		wantPath string
	}{
		{"ForEnv", func() ([]byte, error) { return ListSharedFlowDeploymentsForEnv("sf") }, sfEnvPath + "/sharedflows/sf/deployments"},
		{"ListDeployments", func() ([]byte, error) { return ListDeployments("sf") }, sfBasePath + "/sf/deployments"},
		{"ListRevisionDeployments", func() ([]byte, error) { return ListRevisionDeployments("sf", 3) }, sfEnvPath + "/sharedflows/sf/revisions/3/deployments"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := newRecorder(200, `{"deployments":[]}`)
			clienttest.SetupMockClient(t, rec)
			if _, err := tc.call(); err != nil {
				t.Fatalf("error: %v", err)
			}
			got := rec.last()
			if got.Method != http.MethodGet || got.Path != tc.wantPath {
				t.Errorf("got %s %s, want GET %s", got.Method, got.Path, tc.wantPath)
			}
		})
	}
}

func TestUnitSharedflowsListDeploymentFunctionsError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, errorBody))
	if _, err := ListDeployments("sf"); err == nil {
		t.Error("ListDeployments: expected error")
	}
	if _, err := ListRevisionDeployments("sf", 1); err == nil {
		t.Error("ListRevisionDeployments: expected error")
	}
	if _, err := ListSharedFlowDeploymentsForEnv("sf"); err == nil {
		t.Error("ForEnv: expected error")
	}
	if _, err := ListEnvDeployments(); err == nil {
		t.Error("ListEnvDeployments: expected error")
	}
}

func TestUnitSharedflowsDeploy(t *testing.T) {
	tests := []struct {
		name      string
		overrides bool
		sa        string
		wantQuery string
	}{
		{"plain", false, "", ""},
		{"overrides", true, "", "override=true"},
		{"sa", false, "sa@x.iam", "serviceAccount=sa%40x.iam"},
		{"both", true, "sa@x.iam", "override=true&serviceAccount=sa%40x.iam"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := newRecorder(200, `{"state":"READY"}`)
			clienttest.SetupMockClient(t, rec)
			if _, err := Deploy("sf", 2, tc.overrides, tc.sa); err != nil {
				t.Fatalf("error: %v", err)
			}
			got := rec.last()
			if got.Method != http.MethodPost || got.Path != sfEnvPath+"/sharedflows/sf/revisions/2/deployments" {
				t.Errorf("got %s %s", got.Method, got.Path)
			}
			if got.Query != tc.wantQuery {
				t.Errorf("query = %q, want %q", got.Query, tc.wantQuery)
			}
		})
	}
}

func TestUnitSharedflowsDeployError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(400, errorBody))
	if _, err := Deploy("sf", 1, false, ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitSharedflowsUndeploy(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := Undeploy("sf", 5); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodDelete || got.Path != sfEnvPath+"/sharedflows/sf/revisions/5/deployments" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestUnitSharedflowsUndeployError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(404, notFoundErr))
	if _, err := Undeploy("sf", 5); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitSharedflowsFetch(t *testing.T) {
	rec := newRecorder(200, "zipbytes")
	clienttest.SetupMockClient(t, rec)
	chdirTemp(t)
	if err := Fetch("sf", 2); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Path != sfBasePath+"/sf/revisions/2" || got.Query != "format=bundle" {
		t.Errorf("got %s ?%s", got.Path, got.Query)
	}
	files, _ := filepath.Glob("sf*2.zip")
	if len(files) != 1 {
		t.Fatalf("expected one zip, got %v", files)
	}
	if b, _ := os.ReadFile(files[0]); string(b) != "zipbytes" {
		t.Errorf("zip contents = %q", b)
	}
}

func TestUnitSharedflowsClean(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		switch {
		case r.Method == http.MethodDelete:
			return 200, `{}`
		case strings.HasSuffix(r.URL.Path, "/deployments"):
			return 200, `{"deployments":[{"environment":"test-env","revision":"2"}]}`
		default:
			return 200, `{"name":"sf","revision":["1","2","3"]}`
		}
	}}
	clienttest.SetupMockClient(t, rec)
	if err := Clean("sf", false); err != nil {
		t.Fatalf("error: %v", err)
	}
	var deleted []string
	for _, r := range rec.reqs {
		if r.Method == http.MethodDelete {
			deleted = append(deleted, r.Path)
		}
	}
	want := []string{sfBasePath + "/sf/revisions/1", sfBasePath + "/sf/revisions/3"}
	if strings.Join(deleted, ",") != strings.Join(want, ",") {
		t.Errorf("deleted = %v, want %v", deleted, want)
	}
}

func TestUnitSharedflowsCleanReportOnly(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if strings.HasSuffix(r.URL.Path, "/deployments") {
			return 200, `{"deployments":[{"revision":"2"}]}`
		}
		return 200, `{"name":"sf","revision":["1","2"]}`
	}}
	clienttest.SetupMockClient(t, rec)
	if err := Clean("sf", true); err != nil {
		t.Fatalf("error: %v", err)
	}
	for _, r := range rec.reqs {
		if r.Method == http.MethodDelete {
			t.Errorf("report-only must not delete: %s", r.Path)
		}
	}
}

func TestUnitSharedflowsCleanErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, errorBody))
	if err := Clean("sf", false); err == nil {
		t.Error("expected list error")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `{"deployments":[]}`))
	if err := Clean("sf", false); err == nil {
		t.Error("expected no deployments error")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `bad`))
	if err := Clean("sf", false); err == nil {
		t.Error("expected json error")
	}
}

func TestUnitSharedflowsExportEmpty(t *testing.T) {
	rec := newRecorder(200, `{"sharedFlows":[]}`)
	clienttest.SetupMockClient(t, rec)
	if err := Export(2, t.TempDir(), false, "sp"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Path != sfBasePath || !strings.Contains(got.Query, "includeRevisions=true") || !strings.Contains(got.Query, "space=sp") {
		t.Errorf("got %s ?%s", got.Path, got.Query)
	}
}

func TestUnitSharedflowsExport(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if r.URL.Path == sfBasePath {
			return 200, `{"sharedFlows":[{"name":"a","revision":["1","2"]},{"name":"b","revision":["1"]}]}`
		}
		return 200, "zip"
	}}
	clienttest.SetupMockClient(t, rec)
	chdirTemp(t)
	if err := Export(2, "", false, ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	seen := map[string]bool{}
	for _, r := range rec.reqs {
		seen[r.Path] = true
	}
	for _, p := range []string{sfBasePath + "/a/revisions/2", sfBasePath + "/b/revisions/1"} {
		if !seen[p] {
			t.Errorf("missing request for %s", p)
		}
	}
}

func TestUnitSharedflowsExportAllRevisions(t *testing.T) {
	rec := &recorder{resp: func(r *http.Request) (int, string) {
		if r.URL.Path == sfBasePath {
			return 200, `{"sharedFlows":[{"name":"a","revision":["1","2"]}]}`
		}
		return 200, "zip"
	}}
	clienttest.SetupMockClient(t, rec)
	chdirTemp(t)
	out := t.TempDir()
	if err := Export(1, out, true, ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(out, "*.zip"))
	if len(files) != 2 {
		t.Errorf("expected 2 zips, got %v", files)
	}
}

func TestUnitSharedflowsExportErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, errorBody))
	if err := Export(1, "", false, ""); err == nil {
		t.Error("expected list error")
	}
	clienttest.SetupMockClient(t, newRecorder(200, `bad`))
	if err := Export(1, "", false, ""); err == nil {
		t.Error("expected json error")
	}
}

func TestUnitSharedflowsImport(t *testing.T) {
	rec := newRecorder(200, `{"name":"x"}`)
	clienttest.SetupMockClient(t, rec)
	dir := t.TempDir()
	writeTestBundle(t, dir, "one.zip")
	writeTestBundle(t, dir, "two.zip")
	if err := os.WriteFile(filepath.Join(dir, "skip.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Import(2, dir, "sp"); err != nil {
		t.Fatalf("error: %v", err)
	}
	if rec.count() != 2 {
		t.Fatalf("expected 2 imports, got %d", rec.count())
	}
	for _, r := range rec.reqs {
		if r.Method != http.MethodPost || r.Path != sfBasePath || !strings.Contains(r.Query, "action=import") || !strings.Contains(r.Query, "space=sp") {
			t.Errorf("unexpected request %+v", r)
		}
	}
}

func TestUnitSharedflowsImportEmptyAndMissingFolder(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if err := Import(1, t.TempDir(), ""); err != nil {
		t.Errorf("empty folder: %v", err)
	}
	// a missing folder is tolerated (warning only)
	if err := Import(1, filepath.Join(t.TempDir(), "nope"), ""); err != nil {
		t.Errorf("missing folder: %v", err)
	}
	if rec.count() != 0 {
		t.Errorf("no requests expected, got %d", rec.count())
	}
}

func TestUnitSharedflowsImportServerError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(400, errorBody))
	dir := t.TempDir()
	writeTestBundle(t, dir, "bad.zip")
	if err := Import(1, dir, ""); err == nil {
		t.Error("expected import error")
	}
}

func TestUnitSharedflowsHelpers(t *testing.T) {
	if got := maxRevision([]string{"2", "9", "4"}); got != "9" {
		t.Errorf("maxRevision = %s", got)
	}
	if got := maxRevision(nil); got != "1" {
		t.Errorf("maxRevision(nil) = %s", got)
	}
	if !isRevisionDeployed(map[string]bool{"1": true}, "1") || isRevisionDeployed(map[string]bool{"1": true}, "2") {
		t.Error("isRevisionDeployed mismatch")
	}
	if got := getRevisions(map[string]bool{"7": true}); got != "7" {
		t.Errorf("getRevisions = %s", got)
	}
}

// chdirTemp switches to a fresh temp dir for the test (t.Chdir needs go1.24).
func chdirTemp(t *testing.T) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}
