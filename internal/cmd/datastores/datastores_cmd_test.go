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

package datastores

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

// runCmd executes a subcommand of the datastores command through the command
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
	org, name, targetType, region, id = "", "", "", "", ""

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

const dsListResponse = `{"datastores":[` +
	`{"self":"/organizations/test-org/analytics/datastores/ds-1","displayName":"store-one","targetType":"gcs"},` +
	`{"self":"/organizations/test-org/analytics/datastores/ds-2","displayName":"store-two","targetType":"bigquery"}]}`

func TestCmdDatastoreList(t *testing.T) {
	rec := &recorder{response: dsListResponse}
	out, err := runCmd(t, rec, "list")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/analytics/datastores" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Query != "" {
		t.Errorf("unexpected query %q", req.Query)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"store-one", "store-two"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdDatastoreListTargetType(t *testing.T) {
	rec := &recorder{response: `{"datastores":[]}`}
	_, err := runCmd(t, rec, "list", "--targettype", "gcs")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if got := rec.only(t).Query; got != "targetType=gcs" {
		t.Errorf("query = %q, want targetType=gcs", got)
	}
}

func TestCmdDatastoreListInvalidTargetType(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "list", "--targettype", "bogus")
	if err == nil {
		t.Fatal("expected error for invalid targettype")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdDatastoreGetByID(t *testing.T) {
	rec := &recorder{response: `{"displayName":"store-one","targetType":"gcs"}`}
	out, err := runCmd(t, rec, "get", "--id", "ds-1")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/analytics/datastores/ds-1" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"targetType": "gcs"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdDatastoreGetByName(t *testing.T) {
	rec := &recorder{response: dsListResponse}
	out, err := runCmd(t, rec, "get", "--name", "store-two")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Path != "/v1/organizations/test-org/analytics/datastores" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, "store-two") || strings.Contains(out, "store-one") {
		t.Errorf("stdout should contain only the matching datastore: %q", out)
	}
}

func TestCmdDatastoreGetByNameNotFound(t *testing.T) {
	rec := &recorder{response: dsListResponse}
	_, err := runCmd(t, rec, "get", "--name", "missing")
	if err == nil {
		t.Fatal("expected error when datastore name is not found")
	}
}

func TestCmdDatastoreGetArgValidation(t *testing.T) {
	cases := map[string][]string{
		"neither id nor name": {"get"},
		"both id and name":    {"get", "--id", "a", "--name", "b"},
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

func TestCmdDatastoreDeleteByID(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "delete", "--id", "ds-1")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/analytics/datastores/ds-1" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdDatastoreDeleteByName(t *testing.T) {
	rec := &recorder{response: dsListResponse}
	_, err := runCmd(t, rec, "delete", "--name", "store-two")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.requests) != 2 {
		t.Fatalf("expected list then delete, got %+v", rec.requests)
	}
	if rec.requests[0].Method != http.MethodGet {
		t.Errorf("first request = %+v", rec.requests[0])
	}
	if rec.requests[1].Method != http.MethodDelete ||
		rec.requests[1].Path != "/v1/organizations/test-org/analytics/datastores/ds-2" {
		t.Errorf("second request = %+v", rec.requests[1])
	}
}

func TestCmdDatastoreDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	_, err := runCmd(t, rec, "delete", "--id", "ds-1")
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}
