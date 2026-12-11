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

package specs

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
	// get --contents disables response printing globally; restore it.
	apiclient.EnableCmdPrintHttpResponse()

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

	for _, c := range SpecsCmd.Commands() {
		resetFlags(c)
	}
	resetFlags(SpecsCmd)

	SpecsCmd.SetArgs(args)
	SpecsCmd.SilenceUsage = true
	SpecsCmd.SilenceErrors = true
	var errBuf strings.Builder
	SpecsCmd.SetErr(&errBuf)
	SpecsCmd.SetOut(&errBuf)
	err = SpecsCmd.Execute()

	_ = w.Close()
	os.Stdout = origStdout
	out, _ := io.ReadAll(r)
	clilog.Init(false, false, true, true)
	return string(out), err
}

const specsBase = "/v1/projects/test-project/locations/test-region/apis/petstore/versions/v1/specs"

func withCommon(args ...string) []string {
	return append(args, "--org", "test-project", "--region", "test-region",
		"--api-id", "petstore", "--version", "v1")
}

func TestCmdSpecsList(t *testing.T) {
	rec := &recorder{response: `{"specs":[{"name":"s1"},{"name":"s2"}]}`}
	out, err := runCmd(t, rec, withCommon("list")...)
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != specsBase {
		t.Errorf("path = %s", req.Path)
	}
	for _, n := range []string{"s1", "s2"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdSpecsListWithFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, withCommon("list", "--filter", "name=foo", "--page-size", "5", "--page-token", "tok")...)
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	for _, want := range []string{"filter=name%3Dfoo", "pageSize=5", "pageToken=tok"} {
		if !strings.Contains(req.Query, want) {
			t.Errorf("query %q missing %q", req.Query, want)
		}
	}
}

func TestCmdSpecsListMissingVersion(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "list", "--api-id", "petstore", "--org", "test-project", "--region", "test-region")
	if err == nil {
		t.Fatal("expected error for missing version")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdSpecsGet(t *testing.T) {
	rec := &recorder{response: `{"name":"s1","displayName":"Spec One"}`}
	out, err := runCmd(t, rec, withCommon("get", "--spec-id", "s1")...)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != specsBase+"/s1" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"displayName": "Spec One"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdSpecsGetContents(t *testing.T) {
	out := t.TempDir() + "/spec.yaml"
	// "openapi: 3.0.0" base64-encoded
	rec := &recorder{response: `{"contents":"b3BlbmFwaTogMy4wLjA="}`}
	if _, err := runCmd(t, rec, withCommon("get", "--spec-id", "s1", "--contents", "--output", out)...); err != nil {
		t.Fatalf("get contents failed: %v", err)
	}
	req := rec.only(t)
	if req.Path != specsBase+"/s1/:contents" {
		t.Errorf("path = %s", req.Path)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "openapi: 3.0.0" {
		t.Errorf("file contents = %q", got)
	}
}

func TestCmdSpecsGetContentsWithoutOutput(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, withCommon("get", "--spec-id", "s1", "--contents")...); err == nil {
		t.Fatal("expected error for --contents without --output")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdSpecsGetOutputWithoutContents(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, withCommon("get", "--spec-id", "s1", "--output", t.TempDir()+"/x")...); err == nil {
		t.Fatal("expected error for --output without --contents")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdSpecsGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	if _, err := runCmd(t, rec, withCommon("get", "--spec-id", "nope")...); err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdSpecsGetMissingSpecID(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, withCommon("get")...); err == nil {
		t.Fatal("expected error for missing spec-id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdSpecsDelete(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, withCommon("delete", "--spec-id", "s1")...); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != specsBase+"/s1" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdSpecsDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	if _, err := runCmd(t, rec, withCommon("delete", "--spec-id", "s1")...); err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}
