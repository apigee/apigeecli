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

package instances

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

	for _, c := range InstanceCmd.Commands() {
		resetFlags(c)
	}
	resetFlags(InstanceCmd)

	InstanceCmd.SetArgs(args)
	InstanceCmd.SilenceUsage = true
	InstanceCmd.SilenceErrors = true
	var errBuf strings.Builder
	InstanceCmd.SetErr(&errBuf)
	InstanceCmd.SetOut(&errBuf)
	err = InstanceCmd.Execute()

	_ = w.Close()
	os.Stdout = origStdout
	out, _ := io.ReadAll(r)
	clilog.Init(false, false, true, true)
	return string(out), err
}

const instancesBase = "/v1/projects/test-project/locations/test-region/apiHubInstances"

func TestCmdInstancesList(t *testing.T) {
	rec := &recorder{response: `{"apiHubInstance":{"name":"apiHubInstances/inst1"}}`}
	out, err := runCmd(t, rec, "list", "--org", "test-project", "--region", "test-region")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != instancesBase+":lookup" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	if !strings.Contains(out, "inst1") {
		t.Errorf("stdout missing instance: %q", out)
	}
}

func TestCmdInstancesListServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	if _, err := runCmd(t, rec, "list", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}

func TestCmdInstancesGet(t *testing.T) {
	rec := &recorder{response: `{"name":"apiHubInstances/inst1","state":"ACTIVE"}`}
	out, err := runCmd(t, rec, "get", "--id", "inst1", "--org", "test-project", "--region", "test-region")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != instancesBase+"/inst1" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"state": "ACTIVE"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdInstancesGetMissingID(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "get", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for missing id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdInstancesGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	if _, err := runCmd(t, rec, "get", "--id", "nope", "--org", "test-project", "--region", "test-region"); err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}
