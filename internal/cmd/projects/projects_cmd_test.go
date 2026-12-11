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

package projects

import (
	"encoding/json"
	"internal/apiclient"
	"internal/client/clienttest"
	"internal/clilog"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type recordedRequest struct {
	Method string
	Host   string
	Path   string
	Auth   string
	Body   string
}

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
		Host:   req.Header.Get("X-Orig-Host"),
		Path:   req.URL.Path,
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

// rewriteTransport redirects requests for the fixed Cloud Resource Manager
// host (apiclient.CrmURL) to the mock server.
type rewriteTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (rt rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.Header.Set("X-Orig-Host", r.URL.Host)
	r2.URL.Scheme = rt.target.Scheme
	r2.URL.Host = rt.target.Host
	return rt.base.RoundTrip(r2)
}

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

func runCmd(t *testing.T, h http.Handler, args ...string) (stdout string, err error) {
	t.Helper()
	srv := clienttest.SetupMockClient(t, h)
	target, perr := url.Parse(srv.URL)
	if perr != nil {
		t.Fatal(perr)
	}
	apiclient.SetHTTPClient(&http.Client{Transport: rewriteTransport{target: target, base: srv.Client().Transport}})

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
	projectID = ""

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

func TestCmdProjectsTestIam(t *testing.T) {
	rec := &recorder{response: `{"permissions":["resourcemanager.projects.get"]}`}
	out, err := runCmd(t, rec, "testiam", "--prj", "my-proj")
	if err != nil {
		t.Fatalf("testiam failed: %v", err)
	}

	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Host != "cloudresourcemanager.googleapis.com" {
		t.Errorf("host = %s", req.Host)
	}
	if req.Path != "/v1/projects/my-proj:testIamPermissions" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}

	var body struct {
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		t.Fatalf("request body is not JSON: %v: %s", err, req.Body)
	}
	if len(body.Permissions) != 1 || body.Permissions[0] != "resourcemanager.projects.get" {
		t.Errorf("permissions = %v", body.Permissions)
	}
	if !strings.Contains(out, "resourcemanager.projects.get") {
		t.Errorf("stdout missing response body: %q", out)
	}
}

func TestCmdProjectsTestIamShortFlag(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "testiam", "-p", "short-proj"); err != nil {
		t.Fatalf("testiam failed: %v", err)
	}
	if got := rec.only(t).Path; got != "/v1/projects/short-proj:testIamPermissions" {
		t.Errorf("path = %s", got)
	}
}

func TestCmdProjectsTestIamMissingProject(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "testiam"); err == nil {
		t.Fatal("expected error for missing --prj")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdProjectsTestIamForbidden(t *testing.T) {
	rec := &recorder{status: http.StatusForbidden, response: `{"error":{"code":403,"message":"denied"}}`}
	if _, err := runCmd(t, rec, "testiam", "--prj", "my-proj"); err == nil {
		t.Fatal("expected error for 403 response")
	}
	rec.only(t)
}
