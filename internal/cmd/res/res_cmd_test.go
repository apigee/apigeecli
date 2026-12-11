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

package res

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

// runCmd executes a subcommand of the res command through the command
// tree and returns what was written to stdout. The apiclient is pointed
// at the given handler.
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
	org, env, name, resType, region = "", "", "", "", ""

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

func TestCmdResList(t *testing.T) {
	rec := &recorder{response: `{"resourceFile":[{"name":"a.js","type":"js"}]}`}
	out, err := runCmd(t, rec, "list", "--env", "test-env")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/environments/test-env/resourcefiles" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Query != "" {
		t.Errorf("query = %q, want empty", req.Query)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	if !strings.Contains(out, "a.js") {
		t.Errorf("stdout missing response body: %q", out)
	}
}

func TestCmdResListWithType(t *testing.T) {
	rec := &recorder{response: `{"resourceFile":[]}`}
	_, err := runCmd(t, rec, "list", "--env", "test-env", "--type", "js")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if got := rec.only(t).Query; got != "type=js" {
		t.Errorf("query = %q, want type=js", got)
	}
}

func TestCmdResListInvalidType(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "list", "--env", "test-env", "--type", "bogus")
	if err == nil {
		t.Fatal("expected error for invalid resource type")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdResListMissingEnv(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "list")
	if err == nil {
		t.Fatal("expected error for missing --env")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdResGet(t *testing.T) {
	// The get command downloads the resource into the working directory.
	chdirTemp(t)
	rec := &recorder{response: `console.log("hi");`}
	_, err := runCmd(t, rec, "get", "--env", "test-env", "--name", "a.js", "--type", "js")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/environments/test-env/resourcefiles/js/a.js" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	data, err := os.ReadFile("a.js")
	if err != nil {
		t.Fatalf("downloaded file missing: %v", err)
	}
	if string(data) != `console.log("hi");` {
		t.Errorf("file content = %q", data)
	}
}

func TestCmdResGetMissingType(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get", "--env", "test-env", "--name", "a.js")
	if err == nil {
		t.Fatal("expected error for missing --type")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdResGetInvalidType(t *testing.T) {
	chdirTemp(t)
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get", "--env", "test-env", "--name", "a.js", "--type", "bogus")
	if err == nil {
		t.Fatal("expected error for invalid resource type")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdResDelete(t *testing.T) {
	rec := &recorder{response: `{"name":"a.js","type":"js"}`}
	_, err := runCmd(t, rec, "delete", "--env", "test-env", "--name", "a.js", "--type", "js")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/environments/test-env/resourcefiles/js/a.js" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdResDeleteMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "delete", "--env", "test-env", "--type", "js")
	if err == nil {
		t.Fatal("expected error for missing --name")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdResDeleteInvalidType(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "delete", "--env", "test-env", "--name", "a.js", "--type", "bogus")
	if err == nil {
		t.Fatal("expected error for invalid resource type")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

// chdirTemp changes into a fresh temp dir for the test, so files written by
// the get command do not land in the source tree.
func chdirTemp(t *testing.T) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
}
