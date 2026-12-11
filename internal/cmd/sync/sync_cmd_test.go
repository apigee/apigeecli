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

package sync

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

const (
	getSyncPath = "/v1/organizations/test-org:getSyncAuthorization"
	setSyncPath = "/v1/organizations/test-org:setSyncAuthorization"
)

func TestCmdSyncGet(t *testing.T) {
	rec := &recorder{response: `{"identities":["serviceAccount:sa@p.iam.gserviceaccount.com"],"etag":"abc"}`}
	out, err := runCmd(t, rec, "get")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != getSyncPath {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	if !strings.Contains(out, "sa@p.iam.gserviceaccount.com") {
		t.Errorf("stdout missing identity: %q", out)
	}
}

func TestCmdSyncGetOrgFlag(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "get", "--org", "other-org"); err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if got := rec.only(t).Path; got != "/v1/organizations/other-org:getSyncAuthorization" {
		t.Errorf("path = %s", got)
	}
}

func TestCmdSyncGetServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	if _, err := runCmd(t, rec, "get"); err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}

func TestCmdSyncSet(t *testing.T) {
	rec := &recorder{responses: []string{
		`{"identities":["serviceAccount:old@p.iam.gserviceaccount.com"],"etag":"abc"}`,
		`{"identities":["serviceAccount:old@p.iam.gserviceaccount.com","serviceAccount:new@p.iam.gserviceaccount.com"]}`,
	}}
	_, err := runCmd(t, rec, "set", "--ity", "new@p.iam.gserviceaccount.com")
	if err != nil {
		t.Fatalf("set failed: %v", err)
	}
	if len(rec.requests) != 2 {
		t.Fatalf("expected 2 requests, got %d: %+v", len(rec.requests), rec.requests)
	}
	if rec.requests[0].Path != getSyncPath {
		t.Errorf("first path = %s, want %s", rec.requests[0].Path, getSyncPath)
	}
	set := rec.requests[1]
	if set.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", set.Method)
	}
	if set.Path != setSyncPath {
		t.Errorf("second path = %s, want %s", set.Path, setSyncPath)
	}
	var body struct {
		Identities []string `json:"identities"`
	}
	if err := json.Unmarshal([]byte(set.Body), &body); err != nil {
		t.Fatalf("body is not JSON: %v: %s", err, set.Body)
	}
	want := []string{
		"serviceAccount:old@p.iam.gserviceaccount.com",
		"serviceAccount:new@p.iam.gserviceaccount.com",
	}
	if len(body.Identities) != 2 || body.Identities[0] != want[0] || body.Identities[1] != want[1] {
		t.Errorf("identities = %v, want %v", body.Identities, want)
	}
}

func TestCmdSyncSetAlreadySet(t *testing.T) {
	rec := &recorder{response: `{"identities":["serviceAccount:sa@p.iam.gserviceaccount.com"]}`}
	_, err := runCmd(t, rec, "set", "--ity", "sa@p.iam.gserviceaccount.com")
	if err == nil {
		t.Fatal("expected error for identity already set")
	}
	// Only the get request should have been sent.
	rec.only(t)
}

func TestCmdSyncSetInvalidIdentity(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "set", "--ity", "user@example.com")
	if err == nil {
		t.Fatal("expected error for identity without .iam.gserviceaccount.com")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdSyncSetMissingIdentity(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "set"); err == nil {
		t.Fatal("expected error for missing --ity")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}
