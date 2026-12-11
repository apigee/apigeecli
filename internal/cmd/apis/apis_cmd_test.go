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

package apis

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

// recorder is a mock Apigee handler that records requests and replies
// with a canned JSON response.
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
// and clears the Changed marker. Commands keep flag values in package-level
// variables, so this prevents state leaking between tests.
func resetFlags(cmd *cobra.Command) {
	reset := func(f *pflag.Flag) {
		switch v := f.Value.(type) {
		case pflag.SliceValue:
			_ = v.Replace(nil)
		default:
			if f.Value.Type() == "stringToString" {
				_ = f.Value.Set("")
			} else {
				_ = f.Value.Set(f.DefValue)
			}
		}
		f.Changed = false
	}
	cmd.Flags().VisitAll(reset)
	cmd.InheritedFlags().VisitAll(reset)
	cmd.PersistentFlags().VisitAll(reset)
}

// runCmd executes a subcommand of the apis command through the
// command tree (cobra always runs from the root) and returns what was
// written to stdout. The apiclient is pointed at the given handler.
func runCmd(t *testing.T, h http.Handler, args ...string) (stdout string, err error) {
	t.Helper()
	clienttest.SetupMockClient(t, h)

	// Re-init logging so HTTP responses are written to our pipe.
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

	for _, c := range Cmd.Commands() {
		resetFlags(c)
	}
	resetFlags(Cmd)
	name = ""
	revision = -1
	space = ""
	includeRevisions = false

	Cmd.SetArgs(args)
	Cmd.SilenceUsage = true
	Cmd.SilenceErrors = true
	var errBuf strings.Builder
	Cmd.SetErr(&errBuf)
	Cmd.SetOut(&errBuf)
	err = Cmd.Execute()

	_ = w.Close()
	os.Stdout = origStdout
	out, _ := io.ReadAll(r)
	clilog.Init(false, false, true, true)
	return string(out), err
}

func TestCmdApisList(t *testing.T) {
	rec := &recorder{response: `{"proxies":[{"name":"proxy-a"},{"name":"proxy-b"}]}`}
	out, err := runCmd(t, rec, "list")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}

	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apis" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Query != "" {
		t.Errorf("query = %q, want empty", req.Query)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"proxy-a", "proxy-b"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdApisListWithFlags(t *testing.T) {
	rec := &recorder{response: `{"proxies":[]}`}
	_, err := runCmd(t, rec, "list", "--incl", "--space", "space1")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	for _, want := range []string{"includeRevisions=true", "space=space1"} {
		if !strings.Contains(req.Query, want) {
			t.Errorf("query %q missing %q", req.Query, want)
		}
	}
}

func TestCmdApisListOrgFlag(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "list", "--org", "other-org"); err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if got := rec.only(t).Path; got != "/v1/organizations/other-org/apis" {
		t.Errorf("path = %s", got)
	}
}

func TestCmdApisGet(t *testing.T) {
	rec := &recorder{response: `{"name":"my-proxy","revision":["1","2"]}`}
	out, err := runCmd(t, rec, "get", "--name", "my-proxy")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}

	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apis/my-proxy" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"name": "my-proxy"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdApisGetRevision(t *testing.T) {
	rec := &recorder{response: `{"name":"my-proxy","revision":"3"}`}
	if _, err := runCmd(t, rec, "get", "--name", "my-proxy", "--rev", "3"); err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if got := rec.only(t).Path; got != "/v1/organizations/test-org/apis/my-proxy/revisions/3" {
		t.Errorf("path = %s", got)
	}
}

func TestCmdApisGetMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "get"); err == nil {
		t.Fatal("expected error when --name is missing")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdApisGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	if _, err := runCmd(t, rec, "get", "--name", "missing"); err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdApisDelete(t *testing.T) {
	rec := &recorder{response: `{"name":"my-proxy"}`}
	if _, err := runCmd(t, rec, "delete", "--name", "my-proxy"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}

	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apis/my-proxy" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
}

func TestCmdApisDeleteRevision(t *testing.T) {
	rec := &recorder{response: `{"name":"my-proxy","revision":"2"}`}
	if _, err := runCmd(t, rec, "delete", "--name", "my-proxy", "--rev", "2"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}

	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apis/my-proxy/revisions/2" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdApisDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusConflict, response: `{"error":"deployed"}`}
	if _, err := runCmd(t, rec, "delete", "--name", "my-proxy"); err == nil {
		t.Fatal("expected error for 409 response")
	}
	rec.only(t)
}
