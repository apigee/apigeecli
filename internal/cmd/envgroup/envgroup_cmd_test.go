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

package envgroup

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

const egBase = "/v1/organizations/test-org/envgroups"

func TestCmdEnvgroupList(t *testing.T) {
	rec := &recorder{response: `{"environmentGroups":[{"name":"eg-one"},{"name":"eg-two"}]}`}
	out, err := runCmd(t, rec, "list")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != egBase {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"eg-one", "eg-two"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdEnvgroupListOrgFlag(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "list", "--org", "other-org")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if got := rec.only(t).Path; got != "/v1/organizations/other-org/envgroups" {
		t.Errorf("path = %s", got)
	}
}

func TestCmdEnvgroupGet(t *testing.T) {
	rec := &recorder{response: `{"name":"eg-one","hostnames":["a.example.com"]}`}
	out, err := runCmd(t, rec, "get", "--name", "eg-one")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != egBase+"/eg-one" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, "a.example.com") {
		t.Errorf("stdout missing response: %q", out)
	}
}

func TestCmdEnvgroupGetMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get")
	if err == nil {
		t.Fatal("expected error for missing --name")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdEnvgroupGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	_, err := runCmd(t, rec, "get", "--name", "nope")
	if err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdEnvgroupCreate(t *testing.T) {
	rec := &recorder{response: `{"name":"operations/123"}`}
	_, err := runCmd(t, rec, "create", "--name", "eg-new", "--hosts", "a.example.com", "--hosts", "b.example.com")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != egBase {
		t.Errorf("path = %s", req.Path)
	}
	var body struct {
		Name      string   `json:"name"`
		Hostnames []string `json:"hostnames"`
	}
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		t.Fatalf("request body is not JSON: %v: %s", err, req.Body)
	}
	if body.Name != "eg-new" {
		t.Errorf("name = %q", body.Name)
	}
	if len(body.Hostnames) != 2 || body.Hostnames[0] != "a.example.com" || body.Hostnames[1] != "b.example.com" {
		t.Errorf("hostnames = %v", body.Hostnames)
	}
}

func TestCmdEnvgroupCreateMissingRequiredFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "create", "--name", "eg-new")
	if err == nil {
		t.Fatal("expected error for missing --hosts")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdEnvgroupDelete(t *testing.T) {
	rec := &recorder{response: `{"name":"operations/456"}`}
	_, err := runCmd(t, rec, "delete", "--name", "eg-old")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != egBase+"/eg-old" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdEnvgroupDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	_, err := runCmd(t, rec, "delete", "--name", "eg-old")
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}
