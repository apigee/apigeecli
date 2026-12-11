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

package spaces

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

const spacesPath = "/v1/organizations/test-org/spaces"

func TestCmdSpacesList(t *testing.T) {
	rec := &recorder{response: `{"spaces":[{"name":"space1"},{"name":"space2"}]}`}
	out, err := runCmd(t, rec, "list", "--org", "test-org")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != spacesPath {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, s := range []string{"space1", "space2"} {
		if !strings.Contains(out, s) {
			t.Errorf("stdout missing %s: %q", s, out)
		}
	}
}

func TestCmdSpacesListMissingOrg(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "list")
	if err == nil {
		t.Fatal("expected error for missing required --org flag")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdSpacesGet(t *testing.T) {
	rec := &recorder{response: `{"name":"space1","displayName":"Space 1"}`}
	out, err := runCmd(t, rec, "get", "--org", "test-org", "--name", "space1")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != spacesPath+"/space1" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"displayName": "Space 1"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdSpacesGetMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get", "--org", "test-org")
	if err == nil {
		t.Fatal("expected error for missing --name")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdSpacesGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	_, err := runCmd(t, rec, "get", "--org", "test-org", "--name", "nope")
	if err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdSpacesCreate(t *testing.T) {
	rec := &recorder{response: `{"name":"space1","displayName":"Space 1"}`}
	out, err := runCmd(t, rec, "create", "--org", "test-org",
		"--name", "space1", "--display-name", "Space 1")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != spacesPath {
		t.Errorf("path = %s", req.Path)
	}
	body := jsonBody(t, req.Body)
	if body["name"] != "space1" || body["displayName"] != "Space 1" {
		t.Errorf("body = %v", body)
	}
	if !strings.Contains(out, "space1") {
		t.Errorf("stdout missing response body: %q", out)
	}
}

func TestCmdSpacesCreateMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "create", "--org", "test-org", "--display-name", "Space 1")
	if err == nil {
		t.Fatal("expected error for missing --name")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdSpacesDelete(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "delete", "--org", "test-org", "--name", "space1")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != spacesPath+"/space1" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdSpacesDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	_, err := runCmd(t, rec, "delete", "--org", "test-org", "--name", "space1")
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}
