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

package keystores

import (
	"encoding/json"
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

// runCmd executes a subcommand of the keystores command through the command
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
	org, env, name, region = "", "", "", ""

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

func TestCmdKeystoresList(t *testing.T) {
	rec := &recorder{response: `["ks1","ks2"]`}
	out, err := runCmd(t, rec, "list", "--env", "test-env")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/environments/test-env/keystores" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"ks1", "ks2"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdKeystoresListMissingEnv(t *testing.T) {
	rec := &recorder{response: `[]`}
	_, err := runCmd(t, rec, "list")
	if err == nil {
		t.Fatal("expected error for missing --env")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdKeystoresGet(t *testing.T) {
	rec := &recorder{response: `{"name":"ks1","aliases":["a1"]}`}
	out, err := runCmd(t, rec, "get", "--env", "test-env", "--name", "ks1")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/environments/test-env/keystores/ks1" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"name": "ks1"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdKeystoresGetMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get", "--env", "test-env")
	if err == nil {
		t.Fatal("expected error for missing --name")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdKeystoresGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	_, err := runCmd(t, rec, "get", "--env", "test-env", "--name", "nope")
	if err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdKeystoresDelete(t *testing.T) {
	rec := &recorder{response: `{"name":"ks1"}`}
	_, err := runCmd(t, rec, "delete", "--env", "test-env", "--name", "ks1")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/environments/test-env/keystores/ks1" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdKeystoresDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	_, err := runCmd(t, rec, "delete", "--env", "test-env", "--name", "ks1")
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}

func TestCmdKeystoresCreate(t *testing.T) {
	rec := &recorder{response: `{"name":"ks1"}`}
	_, err := runCmd(t, rec, "create", "--env", "test-env", "--name", "ks1")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/environments/test-env/keystores" {
		t.Errorf("path = %s", req.Path)
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		t.Fatalf("request body is not JSON: %v: %s", err, req.Body)
	}
	if body["name"] != "ks1" {
		t.Errorf("body[name] = %v, want ks1", body["name"])
	}
}

func TestCmdKeystoresCreateMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "create", "--env", "test-env")
	if err == nil {
		t.Fatal("expected error for missing --name")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdKeystoresOrgFlag(t *testing.T) {
	rec := &recorder{response: `[]`}
	_, err := runCmd(t, rec, "list", "--env", "e2", "--org", "other-org")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if got := rec.only(t).Path; got != "/v1/organizations/other-org/environments/e2/keystores" {
		t.Errorf("path = %s", got)
	}
}
