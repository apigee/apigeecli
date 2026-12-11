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

package apps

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
			// stringToString flags are cleared by the caller, since their
			// backing map cannot be reset through pflag.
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

// runCmd executes a subcommand of the apps command through the command
// tree and returns what was written to stdout. The apiclient is pointed at
// the given handler.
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
	org, name, region, appID, id = "", "", "", "", ""
	productName = ""
	status, startKey, ids, keyStatus, apiProduct, pageToken, filter = "", "", "", "", "", "", ""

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

func TestCmdAppsList(t *testing.T) {
	rec := &recorder{response: `{"app":[{"appId":"id-1"},{"appId":"id-2"}]}`}
	out, err := runCmd(t, rec, "list", "--org", "test-org")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apps" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"id-1", "id-2"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdAppsListWithFlags(t *testing.T) {
	rec := &recorder{response: `{"app":[]}`}
	_, err := runCmd(t, rec, "list", "--org", "test-org",
		"--expand", "--incl-cred", "--count", "7", "--key-status", "approved", "--api-product", "prod-a")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	for _, want := range []string{"expand=true", "includeCred=true", "rows=7", "keyStatus=approved", "apiProduct=prod-a"} {
		if !strings.Contains(req.Query, want) {
			t.Errorf("query %q missing %q", req.Query, want)
		}
	}
}

func TestCmdAppsListServerError(t *testing.T) {
	rec := &recorder{status: http.StatusInternalServerError, response: `{"error":"boom"}`}
	_, err := runCmd(t, rec, "list", "--org", "test-org")
	if err == nil {
		t.Fatal("expected error for 500 response")
	}
	rec.only(t)
}

func TestCmdAppsGetByID(t *testing.T) {
	rec := &recorder{response: `{"appId":"id-1","name":"app-a","status":"approved"}`}
	out, err := runCmd(t, rec, "get", "--org", "test-org", "--appId", "id-1")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apps/id-1" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"status": "approved"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdAppsGetByName(t *testing.T) {
	rec := &recorder{response: `{"app":[{"name":"app-a","appId":"id-1"},{"name":"app-b","appId":"id-2"}]}`}
	out, err := runCmd(t, rec, "get", "--org", "test-org", "--name", "app-a")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Path != "/v1/organizations/test-org/apps" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(req.Query, "filter=appName%3Dapp-a") {
		t.Errorf("query = %q, want filter=appName=app-a", req.Query)
	}
	if !strings.Contains(out, "id-1") || strings.Contains(out, "id-2") {
		t.Errorf("stdout should contain only app-a: %q", out)
	}
}

func TestCmdAppsGetNoSelector(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get", "--org", "test-org")
	if err == nil {
		t.Fatal("expected error when no name, appId or product is given")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdAppsGetNameAndIDConflict(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get", "--org", "test-org", "--name", "app-a", "--appId", "id-1")
	if err == nil {
		t.Fatal("expected error when name and appId are both given")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdAppsDelete(t *testing.T) {
	rec := &recorder{response: `{"name":"app-a"}`}
	_, err := runCmd(t, rec, "delete", "--org", "test-org", "--name", "app-a", "--id", "dev-1")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/developers/dev-1/apps/app-a" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
}

func TestCmdAppsDeleteMissingRequiredFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "delete", "--org", "test-org", "--name", "app-a")
	if err == nil {
		t.Fatal("expected error for missing --id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdAppsDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	_, err := runCmd(t, rec, "delete", "--org", "test-org", "--name", "app-a", "--id", "dev-1")
	if err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}
