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

package developers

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

// Note: the client layer applies url.QueryEscape to the email and then
// assigns it to url.URL.Path, so "@" reaches the server as "%40" in the
// decoded Path (sent on the wire as "%2540"). The assertions below record
// that existing behavior.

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

// runCmd executes a subcommand of the developers command through the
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
	email = ""
	// pflag merges into the existing map once a stringToString flag has
	// been set, so hand it a fresh, non-nil map.
	attrs = map[string]string{}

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

func TestCmdDeveloperCreate(t *testing.T) {
	rec := &recorder{response: `{"email":"test@example.com","developerId":"abc"}`}
	out, err := runCmd(t, rec, "create",
		"--email", "test@example.com",
		"--first", "Test",
		"--last", "User",
		"--user", "testuser",
		"--attrs", "team=eng",
	)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/developers" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}

	var body map[string]interface{}
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		t.Fatalf("request body is not JSON: %v: %s", err, req.Body)
	}
	want := map[string]string{
		"email":     "test@example.com",
		"firstName": "Test",
		"lastName":  "User",
		"userName":  "testuser",
	}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("body[%s] = %v, want %s", k, body[k], v)
		}
	}
	attrList, _ := body["attributes"].([]interface{})
	if len(attrList) != 1 {
		t.Fatalf("attributes = %v, want 1 entry", body["attributes"])
	}
	attr, _ := attrList[0].(map[string]interface{})
	if attr["name"] != "team" || attr["value"] != "eng" {
		t.Errorf("attribute = %v, want team=eng", attr)
	}
	if !strings.Contains(out, "developerId") {
		t.Errorf("stdout missing response body: %q", out)
	}
}

func TestCmdDeveloperCreateMissingRequiredFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "create", "--email", "test@example.com")
	if err == nil {
		t.Fatal("expected error for missing required flags")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdDeveloperGet(t *testing.T) {
	rec := &recorder{response: `{"email":"test@example.com","firstName":"Test","status":"active"}`}
	out, err := runCmd(t, rec, "get", "--email", "test@example.com")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}

	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/developers/test%40example.com" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	if !strings.Contains(out, `"status": "active"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdDeveloperGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	_, err := runCmd(t, rec, "get", "--email", "nobody@example.com")
	if err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdDeveloperGetOrgFlag(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get", "--email", "a@example.com", "--org", "other-org")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if got := rec.only(t).Path; got != "/v1/organizations/other-org/developers/a%40example.com" {
		t.Errorf("path = %s", got)
	}
}

func TestCmdDeveloperList(t *testing.T) {
	rec := &recorder{response: `{"developer":[{"email":"a@example.com"},{"email":"b@example.com"}]}`}
	out, err := runCmd(t, rec, "list")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}

	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/developers" {
		t.Errorf("path = %s", req.Path)
	}
	for _, e := range []string{"a@example.com", "b@example.com"} {
		if !strings.Contains(out, e) {
			t.Errorf("stdout missing %s: %q", e, out)
		}
	}
}

func TestCmdDeveloperListWithFlags(t *testing.T) {
	rec := &recorder{response: `{"developer":[]}`}
	_, err := runCmd(t, rec, "list", "--count", "5", "--expand", "--start-key", "a@example.com")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	for _, want := range []string{"count=5", "expand=true", "startKey=a%40example.com"} {
		if !strings.Contains(req.Query, want) {
			t.Errorf("query %q missing %q", req.Query, want)
		}
	}
}

func TestCmdDeveloperDelete(t *testing.T) {
	rec := &recorder{response: `{"email":"test@example.com"}`}
	_, err := runCmd(t, rec, "delete", "--email", "test@example.com")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}

	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/developers/test%40example.com" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
}

func TestCmdDeveloperDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	_, err := runCmd(t, rec, "delete", "--email", "test@example.com")
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}
