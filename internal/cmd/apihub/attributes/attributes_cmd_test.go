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

package attributes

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

	for _, c := range AttributeCmd.Commands() {
		resetFlags(c)
	}
	resetFlags(AttributeCmd)

	AttributeCmd.SetArgs(args)
	AttributeCmd.SilenceUsage = true
	AttributeCmd.SilenceErrors = true
	var errBuf strings.Builder
	AttributeCmd.SetErr(&errBuf)
	AttributeCmd.SetOut(&errBuf)
	err = AttributeCmd.Execute()

	_ = w.Close()
	os.Stdout = origStdout
	out, _ := io.ReadAll(r)
	clilog.Init(false, false, true, true)
	return string(out), err
}

const AttributesBase = "/v1/projects/test-project/locations/test-region/attributes"

func TestCmdAttributesList(t *testing.T) {
	rec := &recorder{response: `{"attributes":[{"name":"attributes/alpha"},{"name":"attributes/beta"}]}`}
	out, err := runCmd(t, rec, "list", "--org", "test-project", "--region", "test-region")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != AttributesBase {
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

func TestCmdAttributesListWithFlags(t *testing.T) {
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

func TestCmdAttributesListNoFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "list", "--org", "test-project", "--region", "test-region"); err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if q := rec.only(t).Query; q != "" {
		t.Errorf("query = %q, want empty", q)
	}
}

func TestCmdAttributesListServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	if _, err := runCmd(t, rec, "list", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}

func TestCmdAttributesGet(t *testing.T) {
	rec := &recorder{response: `{"name":"attributes/alpha","displayName":"Alpha Item"}`}
	out, err := runCmd(t, rec, "get", "--id", "alpha", "--org", "test-project", "--region", "test-region")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != AttributesBase+"/alpha" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"displayName": "Alpha Item"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdAttributesGetMissingID(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "get", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for missing id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdAttributesGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	if _, err := runCmd(t, rec, "get", "--id", "nope", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdAttributesDelete(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "delete", "--id", "alpha", "--org", "test-project", "--region", "test-region"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != AttributesBase+"/alpha" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdAttributesDeleteMissingID(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "delete", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for missing id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdAttributesDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	if _, err := runCmd(t, rec, "delete", "--id", "alpha", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}

func TestCmdAttributesGetSystem(t *testing.T) {
	cases := map[string]string{
		"--slo":         "system-slo",
		"--env":         "system-environment",
		"--deployments": "system-deployment-type",
		"--spec-types":  "system-spec-type",
	}
	for flag, id := range cases {
		rec := &recorder{response: `{}`}
		if _, err := runCmd(t, rec, "get", flag, "--org", "test-project", "--region", "test-region"); err != nil {
			t.Fatalf("get %s failed: %v", flag, err)
		}
		if p := rec.only(t).Path; p != AttributesBase+"/"+id {
			t.Errorf("%s: path = %s, want %s/%s", flag, p, AttributesBase, id)
		}
	}
}

func TestCmdAttributesGetConflictingFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "get", "--id", "x", "--slo", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error mixing id and --slo")
	}
	if _, err := runCmd(t, rec, "get", "--slo", "--env", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error mixing --slo and --env")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdAttributesCreate(t *testing.T) {
	rec := &recorder{response: `{"name":"attributes/team"}`}
	_, err := runCmd(t, rec, "create", "--id", "team", "--display-name", "Team",
		"--scope", "API", "--data-type", "STRING", "--description", "owning team",
		"--org", "test-project", "--region", "test-region")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != AttributesBase {
		t.Errorf("path = %s", req.Path)
	}
	if req.Query != "attributeId=team" {
		t.Errorf("query = %q", req.Query)
	}
	for _, want := range []string{`"displayName":"Team"`, `"scope":"API"`, `"dataType":"STRING"`,
		`"description":"owning team"`, `"cardinality":1`} {
		if !strings.Contains(req.Body, want) {
			t.Errorf("body %q missing %s", req.Body, want)
		}
	}
}

func TestCmdAttributesCreateAllowedValues(t *testing.T) {
	f := t.TempDir() + "/values.json"
	if err := os.WriteFile(f, []byte(`[{"id":"a","displayName":"A","description":"d"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "create", "--id", "tier", "--display-name", "Tier",
		"--scope", "API", "--data-type", "ENUM", "--allowed-values", f,
		"--org", "test-project", "--region", "test-region")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if body := rec.only(t).Body; !strings.Contains(body, `"allowedValues"`) {
		t.Errorf("body missing allowedValues: %q", body)
	}
}

func TestCmdAttributesCreateMissingRequired(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "create", "--id", "team", "--org", "test-project", "--region", "test-region")
	if err == nil {
		t.Fatal("expected error for missing required flags")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}
