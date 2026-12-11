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

package ops

import (
	"encoding/json"
	"internal/apiclient"
	"internal/client/clienttest"
	"internal/clilog"
	"io"
	"net/http"
	"os"
	"strings"
	gosync "sync"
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
// with a canned JSON response. If responses is set, they are served in
// order (the last one repeats); otherwise response is used.
type recorder struct {
	mu        gosync.Mutex
	requests  []recordedRequest
	status    int
	response  string
	responses []string
}

func (r *recorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	idx := len(r.requests)
	r.requests = append(r.requests, recordedRequest{
		Method: req.Method,
		Path:   req.URL.Path,
		Query:  req.URL.RawQuery,
		Auth:   req.Header.Get("Authorization"),
		Body:   string(body),
	})
	resp := r.response
	if len(r.responses) > 0 {
		if idx >= len(r.responses) {
			idx = len(r.responses) - 1
		}
		resp = r.responses[idx]
	}
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.status != 0 {
		w.WriteHeader(r.status)
	}
	_, _ = w.Write([]byte(resp))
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

// runCmd executes a subcommand of the command tree and returns what was
// written to stdout. The apiclient is pointed at the given handler.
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

	for _, c := range Cmd.Commands() {
		resetFlags(c)
	}
	resetFlags(Cmd)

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

// jsonBody decodes a request body into a map.
func jsonBody(t *testing.T, body string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("request body is not JSON: %v: %s", err, body)
	}
	return m
}

var _ = jsonBody

const opsPath = "/v1/organizations/test-org/operations"

const opsResponse = `{"operations":[
  {"name":"organizations/test-org/operations/op1","metadata":{"state":"FINISHED"}},
  {"name":"organizations/test-org/operations/op2","metadata":{"state":"FINISHED"},"error":{"code":3,"message":"bad"}},
  {"name":"organizations/test-org/operations/op3","metadata":{"state":"IN_PROGRESS"}}
]}`

func TestCmdOpsList(t *testing.T) {
	rec := &recorder{response: opsResponse}
	out, err := runCmd(t, rec, "list", "--state", "FINISHED", "--complete-state", "Both")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != opsPath {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, s := range []string{"op1", "op2"} {
		if !strings.Contains(out, s) {
			t.Errorf("stdout missing %s: %q", s, out)
		}
	}
	if strings.Contains(out, "op3") {
		t.Errorf("stdout should not include IN_PROGRESS op3: %q", out)
	}
}

func TestCmdOpsListFilterSuccess(t *testing.T) {
	rec := &recorder{response: opsResponse}
	out, err := runCmd(t, rec, "list", "--state", "FINISHED", "--complete-state", "Success")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	rec.only(t)
	if !strings.Contains(out, "op1") || strings.Contains(out, "op2") || strings.Contains(out, "op3") {
		t.Errorf("expected only op1 in output: %q", out)
	}
}

func TestCmdOpsListFilterFailed(t *testing.T) {
	rec := &recorder{response: opsResponse}
	out, err := runCmd(t, rec, "list", "--state", "FINISHED", "--complete-state", "Failed")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	rec.only(t)
	if !strings.Contains(out, "op2") || strings.Contains(out, "op1") || strings.Contains(out, "op3") {
		t.Errorf("expected only op2 in output: %q", out)
	}
}

func TestCmdOpsListInvalidState(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "list", "--state", "BOGUS", "--complete-state", "Both"); err == nil {
		t.Fatal("expected error for invalid --state")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdOpsListInvalidCompleteState(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "list", "--state", "FINISHED", "--complete-state", "Nope"); err == nil {
		t.Fatal("expected error for invalid --complete-state")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdOpsListMissingState(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "list"); err == nil {
		t.Fatal("expected error for missing required flags")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdOpsGet(t *testing.T) {
	rec := &recorder{response: `{"name":"organizations/test-org/operations/op1","done":true}`}
	out, err := runCmd(t, rec, "get", "--name", "op1")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != opsPath+"/op1" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"done": true`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdOpsGetMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "get"); err == nil {
		t.Fatal("expected error for missing --name")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdOpsGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	if _, err := runCmd(t, rec, "get", "--name", "nope"); err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}
