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

package versions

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

	for _, c := range ApiVersionsCmd.Commands() {
		resetFlags(c)
	}
	resetFlags(ApiVersionsCmd)

	ApiVersionsCmd.SetArgs(args)
	ApiVersionsCmd.SilenceUsage = true
	ApiVersionsCmd.SilenceErrors = true
	var errBuf strings.Builder
	ApiVersionsCmd.SetErr(&errBuf)
	ApiVersionsCmd.SetOut(&errBuf)
	err = ApiVersionsCmd.Execute()

	_ = w.Close()
	os.Stdout = origStdout
	out, _ := io.ReadAll(r)
	clilog.Init(false, false, true, true)
	return string(out), err
}

const versionsBase = "/v1/projects/test-project/locations/test-region/apis/petstore/versions"

func withCommon(args ...string) []string {
	return append(args, "--org", "test-project", "--region", "test-region")
}

func TestCmdVersionsList(t *testing.T) {
	rec := &recorder{response: `{"versions":[{"name":"v1"},{"name":"v2"}]}`}
	out, err := runCmd(t, rec, withCommon("list", "--api-id", "petstore")...)
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != versionsBase {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"v1", "v2"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdVersionsListWithFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, withCommon("list", "--api-id", "petstore",
		"--filter", "name=foo", "--page-size", "5", "--page-token", "tok")...)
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

func TestCmdVersionsListMissingAPIID(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, withCommon("list")...); err == nil {
		t.Fatal("expected error for missing api-id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdVersionsGet(t *testing.T) {
	rec := &recorder{response: `{"name":"v1","displayName":"Version One"}`}
	out, err := runCmd(t, rec, withCommon("get", "--api-id", "petstore", "--id", "v1")...)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != versionsBase+"/v1" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"displayName": "Version One"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdVersionsGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	if _, err := runCmd(t, rec, withCommon("get", "--api-id", "petstore", "--id", "nope")...); err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdVersionsGetMissingAPIID(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, withCommon("get", "--id", "v1")...); err == nil {
		t.Fatal("expected error for missing api-id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdVersionsDelete(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, withCommon("delete", "--api-id", "petstore", "--id", "v1")...); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != versionsBase+"/v1" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdVersionsDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	if _, err := runCmd(t, rec, withCommon("delete", "--api-id", "petstore", "--id", "v1")...); err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}

func TestCmdVersionsCreate(t *testing.T) {
	f := t.TempDir() + "/ver.json"
	const payload = `{"displayName":"Version One"}`
	if err := os.WriteFile(f, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{response: `{"name":"v1"}`}
	if _, err := runCmd(t, rec, withCommon("create", "--api-id", "petstore", "--id", "v1", "--file", f)...); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != versionsBase {
		t.Errorf("path = %s", req.Path)
	}
	if req.Query != "versionId=v1" {
		t.Errorf("query = %q", req.Query)
	}
	if req.Body != payload {
		t.Errorf("body = %q, want %q", req.Body, payload)
	}
}

func TestCmdVersionsCreateNoID(t *testing.T) {
	f := t.TempDir() + "/ver.json"
	if err := os.WriteFile(f, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, withCommon("create", "--api-id", "petstore", "--file", f)...); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if q := rec.only(t).Query; q != "" {
		t.Errorf("query = %q, want empty", q)
	}
}

func TestCmdVersionsCreateMissingFile(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, withCommon("create", "--api-id", "petstore", "--id", "v1",
		"--file", t.TempDir()+"/nope.json")...); err == nil {
		t.Fatal("expected error for unreadable file")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}
