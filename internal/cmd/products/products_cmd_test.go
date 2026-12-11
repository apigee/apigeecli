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

package products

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

// runCmd executes a subcommand of the products command through the command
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
	org, name, region, space = "", "", "", ""
	description, approval, displayName, quota, quotaInterval, quotaUnit = "", "", "", "", "", ""
	llmQuota, llmQuotaInterval, llmQuotaUnit = "", "", ""
	startKey = ""
	// pflag merges into the existing map once a stringToString flag has
	// been set, so hand it fresh, non-nil maps.
	attrs = map[string]string{}
	filter = map[string]string{}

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

func TestCmdProductsList(t *testing.T) {
	rec := &recorder{response: `{"apiProduct":[{"name":"prod-a"},{"name":"prod-b"}]}`}
	out, err := runCmd(t, rec, "list", "--org", "test-org")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apiproducts" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(req.Query, "expand=false") {
		t.Errorf("query = %q, want expand=false", req.Query)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	for _, n := range []string{"prod-a", "prod-b"} {
		if !strings.Contains(out, n) {
			t.Errorf("stdout missing %s: %q", n, out)
		}
	}
}

func TestCmdProductsListWithFlags(t *testing.T) {
	rec := &recorder{response: `{"apiProduct":[]}`}
	_, err := runCmd(t, rec, "list", "--org", "test-org", "--count", "5", "--expand", "--start", "prod-a")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	for _, want := range []string{"count=5", "expand=true", "startKey=prod-a"} {
		if !strings.Contains(req.Query, want) {
			t.Errorf("query %q missing %q", req.Query, want)
		}
	}
}

func TestCmdProductsListInvalidFilter(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "list", "--org", "test-org", "--filter", "foo=bar")
	if err == nil {
		t.Fatal("expected error for invalid filter")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdProductsGet(t *testing.T) {
	rec := &recorder{response: `{"name":"prod-a","approvalType":"auto"}`}
	out, err := runCmd(t, rec, "get", "--org", "test-org", "--name", "prod-a")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apiproducts/prod-a" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"approvalType": "auto"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdProductsGetMissingName(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "get", "--org", "test-org")
	if err == nil {
		t.Fatal("expected error for missing name")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdProductsGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	_, err := runCmd(t, rec, "get", "--org", "test-org", "--name", "nope")
	if err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdProductsDelete(t *testing.T) {
	rec := &recorder{response: `{"name":"prod-a"}`}
	_, err := runCmd(t, rec, "delete", "--org", "test-org", "--name", "prod-a")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apiproducts/prod-a" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
}

func TestCmdProductsDeleteServerError(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":"denied"}`}
	_, err := runCmd(t, rec, "delete", "--org", "test-org", "--name", "prod-a")
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}

func TestCmdProductsCreate(t *testing.T) {
	rec := &recorder{response: `{"name":"prod-a"}`}
	out, err := runCmd(t, rec, "create", "--org", "test-org",
		"--name", "prod-a",
		"--display-name", "Product A",
		"--approval", "auto",
		"--desc", "a product",
		"--envs", "dev",
		"--envs", "prod",
		"--proxies", "proxy1",
		"--quota", "100",
		"--interval", "1",
		"--unit", "minute",
		"--attrs", "access=public",
	)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != "/v1/organizations/test-org/apiproducts" {
		t.Errorf("path = %s", req.Path)
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		t.Fatalf("request body is not JSON: %v: %s", err, req.Body)
	}
	want := map[string]string{
		"name":          "prod-a",
		"displayName":   "Product A",
		"approvalType":  "auto",
		"description":   "a product",
		"quota":         "100",
		"quotaInterval": "1",
		"quotaTimeUnit": "minute",
	}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("body[%s] = %v, want %s", k, body[k], v)
		}
	}
	envs, _ := body["environments"].([]interface{})
	if len(envs) != 2 || envs[0] != "dev" || envs[1] != "prod" {
		t.Errorf("environments = %v, want [dev prod]", body["environments"])
	}
	proxies, _ := body["proxies"].([]interface{})
	if len(proxies) != 1 || proxies[0] != "proxy1" {
		t.Errorf("proxies = %v, want [proxy1]", body["proxies"])
	}
	attrList, _ := body["attributes"].([]interface{})
	if len(attrList) != 1 {
		t.Fatalf("attributes = %v, want 1 entry", body["attributes"])
	}
	attr, _ := attrList[0].(map[string]interface{})
	if attr["name"] != "access" || attr["value"] != "public" {
		t.Errorf("attribute = %v, want access=public", attr)
	}
	if !strings.Contains(out, "prod-a") {
		t.Errorf("stdout missing response body: %q", out)
	}
}

func TestCmdProductsCreateMissingRequiredFlags(t *testing.T) {
	rec := &recorder{response: `{}`}
	_, err := runCmd(t, rec, "create", "--org", "test-org", "--name", "prod-a")
	if err == nil {
		t.Fatal("expected error for missing required flags")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}
