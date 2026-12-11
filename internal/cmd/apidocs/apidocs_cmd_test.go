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

package apidocs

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

// runCmd executes a subcommand of the apidocs command through the command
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
	org, siteid, id, name, region = "", "", "", "", ""
	pageSize, pageToken = -1, ""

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

func TestCmdAPIDocList(t *testing.T) {
	rec := &recorder{response: `{"data":[{"id":"1","title":"Doc One"},{"id":"2","title":"Doc Two"}]}`}
	out, err := runCmd(t, rec, "list", "--siteid", "mysite")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/sites/mysite/apidocs" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"Doc One", "Doc Two"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdAPIDocListWithFlags(t *testing.T) {
	rec := &recorder{response: `{"data":[]}`}
	_, err := runCmd(t, rec, "list", "--siteid", "mysite", "--page-size", "5", "--page-token", "tok")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	for _, want := range []string{"pageSize=5", "pageToken=tok"} {
		if !strings.Contains(req.Query, want) {
			t.Errorf("query %q missing %q", req.Query, want)
		}
	}
}

func TestCmdAPIDocListMissingSiteID(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "list")
	if err == nil {
		t.Fatal("expected error for missing siteid")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdAPIDocGetByID(t *testing.T) {
	rec := &recorder{response: `{"data":{"id":"42","title":"Doc","published":true}}`}
	out, err := runCmd(t, rec, "get", "--siteid", "mysite", "--id", "42")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/sites/mysite/apidocs/42" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"published": true`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdAPIDocGetByTitle(t *testing.T) {
	rec := &recorder{response: `{"data":[{"id":"1","title":"Doc One"},{"id":"2","title":"Doc Two"}]}`}
	out, err := runCmd(t, rec, "get", "--siteid", "mysite", "--title", "Doc Two")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Path != "/v1/organizations/test-org/sites/mysite/apidocs" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, "Doc Two") || strings.Contains(out, "Doc One") {
		t.Errorf("stdout should contain only the matching doc: %q", out)
	}
}

func TestCmdAPIDocGetByTitleNotFound(t *testing.T) {
	rec := &recorder{response: `{"data":[{"id":"1","title":"Doc One"}]}`}
	_, err := runCmd(t, rec, "get", "--siteid", "mysite", "--title", "Nope")
	if err == nil {
		t.Fatal("expected error when title is not found")
	}
}

func TestCmdAPIDocGetArgValidation(t *testing.T) {
	cases := map[string][]string{
		"neither title nor id": {"get", "--siteid", "mysite"},
		"both title and id":    {"get", "--siteid", "mysite", "--title", "a", "--id", "b"},
		"no siteid":            {"get", "--id", "b"},
	}
	for label, args := range cases {
		t.Run(label, func(t *testing.T) {
			rec := &recorder{response: `{}`}
			if _, err := runCmd(t, rec, args...); err == nil {
				t.Fatal("expected validation error")
			}
			if len(rec.requests) != 0 {
				t.Errorf("no request expected, got %+v", rec.requests)
			}
		})
	}
}
