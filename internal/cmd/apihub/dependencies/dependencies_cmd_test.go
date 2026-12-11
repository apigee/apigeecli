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

package dependencies

import (
	"internal/apiclient"
	"internal/client/clienttest"
	"internal/clilog"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// recordedRequest holds what the mock server received.
type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Auth   string
	Body   string
}

// recorder is a mock handler that records requests and replies with a
// canned JSON response.
type recorder struct {
	mu       sync.Mutex
	requests []recordedRequest
	status   int
	response string
}

func (r *recorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	r.requests = append(r.requests, recordedRequest{
		Method: req.Method,
		Path:   req.URL.Path,
		Query:  req.URL.RawQuery,
		Auth:   req.Header.Get("Authorization"),
		Body:   string(body),
	})
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.status != 0 {
		w.WriteHeader(r.status)
	}
	_, _ = w.Write([]byte(r.response))
}

func (r *recorder) only(t *testing.T) recordedRequest {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.requests) != 1 {
		t.Fatalf("expected exactly 1 request, got %d: %+v", len(r.requests), r.requests)
	}
	return r.requests[0]
}

// resetFlags restores every flag reachable from cmd to its default value
// and clears the Changed marker, so flag state does not leak between tests.
func resetFlags(cmd *cobra.Command) {
	reset := func(f *pflag.Flag) {
		switch v := f.Value.(type) {
		case pflag.SliceValue:
			_ = v.Replace(nil)
		default:
			if f.Value.Type() != "stringToString" {
				_ = f.Value.Set(f.DefValue)
			}
		}
		f.Changed = false
	}
	cmd.Flags().VisitAll(reset)
	cmd.InheritedFlags().VisitAll(reset)
	cmd.PersistentFlags().VisitAll(reset)
}

// runCmd executes a subcommand through the command tree and returns what
// was written to stdout. The apiclient is pointed at the given handler.
func runCmd(t *testing.T, h http.Handler, args ...string) (stdout string, err error) {
	t.Helper()
	clienttest.SetupMockClient(t, h)

	origStdout := os.Stdout
	r, w, perr := os.Pipe()
	if perr != nil {
		t.Fatal(perr)
	}
	os.Stdout = w
	clilog.Init(false, false, false, true)
	apiclient.NewApigeeClient(apiclient.ApigeeClientOptions{
		Org:         "test-org",
		Env:         "test-env",
		Token:       "test-token",
		ProjectID:   "test-project",
		TokenCheck:  true,
		PrintOutput: true,
	})

	for _, c := range DependencyCmd.Commands() {
		resetFlags(c)
	}
	resetFlags(DependencyCmd)

	DependencyCmd.SetArgs(args)
	DependencyCmd.SilenceUsage = true
	DependencyCmd.SilenceErrors = true
	var errBuf strings.Builder
	DependencyCmd.SetErr(&errBuf)
	DependencyCmd.SetOut(&errBuf)
	err = DependencyCmd.Execute()

	_ = w.Close()
	os.Stdout = origStdout
	out, _ := io.ReadAll(r)
	clilog.Init(false, false, true, true)
	return string(out), err
}

const DependenciesBase = "/v1/projects/test-project/locations/test-region/dependencies"

func TestCmdDependenciesList(t *testing.T) {
	rec := &recorder{response: `{"dependencies":[{"name":"dependencies/alpha"},{"name":"dependencies/beta"}]}`}
	out, err := runCmd(t, rec, "list", "--org", "test-project", "--region", "test-region")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != DependenciesBase {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"alpha", "beta"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdDependenciesListWithFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "list", "--org", "test-project", "--region", "test-region",
		"--filter", "name=foo", "--page-size", "5", "--page-token", "tok")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	for _, want := range []string{"filter=name%3Dfoo", "pageSize=5", "pageToken=tok"} {
		if !strings.Contains(req.Query, want) {
			t.Errorf("query %q missing %q", req.Query, want)
		}
	}
}

func TestCmdDependenciesListNoFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "list", "--org", "test-project", "--region", "test-region"); err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if q := rec.only(t).Query; q != "" {
		t.Errorf("query = %q, want empty", q)
	}
}

func TestCmdDependenciesListServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	if _, err := runCmd(t, rec, "list", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}

func TestCmdDependenciesGet(t *testing.T) {
	rec := &recorder{response: `{"name":"dependencies/alpha","displayName":"Alpha Item"}`}
	out, err := runCmd(t, rec, "get", "--id", "alpha", "--org", "test-project", "--region", "test-region")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != DependenciesBase+"/alpha" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"displayName": "Alpha Item"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdDependenciesGetMissingID(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "get", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for missing id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdDependenciesGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	if _, err := runCmd(t, rec, "get", "--id", "nope", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdDependenciesDelete(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "delete", "--id", "alpha", "--org", "test-project", "--region", "test-region"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != DependenciesBase+"/alpha" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdDependenciesDeleteMissingID(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "delete", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for missing id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdDependenciesDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	if _, err := runCmd(t, rec, "delete", "--id", "alpha", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}

const (
	extAPIRes = "projects/p/locations/l/apis/a/externalApis/e"
	opRes     = "projects/p/locations/l/apis/a/versions/v/operations/o"
)

func TestCmdDependenciesCreate(t *testing.T) {
	rec := &recorder{response: `{"name":"dependencies/dep1"}`}
	_, err := runCmd(t, rec, "create", "--id", "dep1", "--description", "a dep",
		"--consumer-display-name", "cons", "--consumer-op-res-name", opRes,
		"--supplier-display-name", "supp", "--supplier-ext-api-res-name", extAPIRes,
		"--org", "test-project", "--region", "test-region")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != DependenciesBase {
		t.Errorf("path = %s", req.Path)
	}
	if req.Query != "dependencyId=dep1" {
		t.Errorf("query = %q", req.Query)
	}
	for _, want := range []string{`"description":"a dep"`, `"operationResourceName":"` + opRes + `"`,
		`"externalApiResourceName":"` + extAPIRes + `"`, `"displayName":"cons"`, `"displayName":"supp"`} {
		if !strings.Contains(req.Body, want) {
			t.Errorf("body %q missing %s", req.Body, want)
		}
	}
}

func TestCmdDependenciesCreateValidation(t *testing.T) {
	cases := map[string][]string{
		"no consumer":    {"--supplier-ext-api-res-name", extAPIRes},
		"no supplier":    {"--consumer-op-res-name", opRes},
		"both consumers": {"--consumer-op-res-name", opRes, "--consumer-ext-api-res-name", extAPIRes, "--supplier-ext-api-res-name", extAPIRes},
		"both suppliers": {"--consumer-op-res-name", opRes, "--supplier-op-res-name", opRes, "--supplier-ext-api-res-name", extAPIRes},
		"bad pattern":    {"--consumer-op-res-name", "bogus", "--supplier-ext-api-res-name", extAPIRes},
	}
	for name, extra := range cases {
		rec := &recorder{response: `{}`}
		args := append([]string{"create", "--id", "dep1", "--org", "test-project", "--region", "test-region"}, extra...)
		if _, err := runCmd(t, rec, args...); err == nil {
			t.Errorf("%s: expected error", name)
		}
		if len(rec.requests) != 0 {
			t.Errorf("%s: no request expected, got %+v", name, rec.requests)
		}
	}
}

func TestCmdDependenciesCreateMissingID(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "create", "--consumer-op-res-name", opRes, "--supplier-ext-api-res-name", extAPIRes,
		"--org", "test-project", "--region", "test-region")
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}
