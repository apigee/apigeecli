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

package appgroups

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

// runCmd executes a subcommand of the appgroups command through the command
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
	org, region = "", ""
	name, filter, pageToken, pageSize = "", "", "", -1
	channelID, channelURI, displayName = "", "", ""
	// pflag merges into the existing map once a stringToString flag has
	// been set, so hand it a fresh, non-nil map.
	attrs, devs = map[string]string{}, map[string]string{}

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

func TestCmdAppGroupList(t *testing.T) {
	rec := &recorder{response: `{"appGroups":[{"name":"grp-a"},{"name":"grp-b"}]}`}
	out, err := runCmd(t, rec, "list")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/appgroups" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"grp-a", "grp-b"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdAppGroupListWithFlags(t *testing.T) {
	rec := &recorder{response: `{"appGroups":[]}`}
	_, err := runCmd(t, rec, "list", "--page-size", "10", "--page-token", "tok", "--filter", "status=active")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	for _, want := range []string{"pageSize=10", "pageToken=tok", "filter=status%3Dactive"} {
		if !strings.Contains(req.Query, want) {
			t.Errorf("query %q missing %q", req.Query, want)
		}
	}
}

func TestCmdAppGroupGet(t *testing.T) {
	rec := &recorder{response: `{"name":"grp-a","status":"active"}`}
	out, err := runCmd(t, rec, "get", "--name", "grp-a")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/appgroups/grp-a" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"status": "active"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdAppGroupGetMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get")
	if err == nil {
		t.Fatal("expected error for missing name")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdAppGroupGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	_, err := runCmd(t, rec, "get", "--name", "nope")
	if err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdAppGroupCreate(t *testing.T) {
	rec := &recorder{response: `{"name":"grp-a","appGroupId":"abc"}`}
	out, err := runCmd(t, rec, "create",
		"--name", "grp-a",
		"--display-name", "Group A",
		"--channelid", "chan1",
		"--channelurl", "https://example.com/store",
		"--attrs", "team=eng",
	)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/appgroups" {
		t.Errorf("path = %s", req.Path)
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		t.Fatalf("request body is not JSON: %v: %s", err, req.Body)
	}
	want := map[string]string{
		"name":        "grp-a",
		"displayName": "Group A",
		"channelId":   "chan1",
		"channelUri":  "https://example.com/store",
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
	if !strings.Contains(out, "appGroupId") {
		t.Errorf("stdout missing response body: %q", out)
	}
}

func TestCmdAppGroupCreateMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "create", "--display-name", "x")
	if err == nil {
		t.Fatal("expected error for missing required name flag")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdAppGroupDelete(t *testing.T) {
	rec := &recorder{response: `{"name":"grp-a"}`}
	_, err := runCmd(t, rec, "delete", "--name", "grp-a")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/appgroups/grp-a" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
}

func TestCmdAppGroupDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	_, err := runCmd(t, rec, "delete", "--name", "grp-a")
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}
