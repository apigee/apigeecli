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

package iam

import (
	"encoding/base64"
	"encoding/json"
	"internal/apiclient"
	"internal/client/clienttest"
	"internal/clilog"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// The IAM client code calls fixed Google hosts (iam.googleapis.com and
// cloudresourcemanager.googleapis.com), so the tests redirect every request
// to the mock server and route on the request path.

type recordedRequest struct {
	Method string
	Host   string
	Path   string
	Auth   string
	Body   string
}

// iamMock records requests and answers by path suffix.
type iamMock struct {
	mu       sync.Mutex
	requests []recordedRequest
	// failSuffix makes any request whose path ends with it return 403.
	failSuffix string
}

func (m *iamMock) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	m.mu.Lock()
	m.requests = append(m.requests, recordedRequest{
		Method: req.Method,
		Host:   req.Header.Get("X-Orig-Host"),
		Path:   req.URL.Path,
		Auth:   req.Header.Get("Authorization"),
		Body:   string(body),
	})
	m.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if m.failSuffix != "" && strings.HasSuffix(req.URL.Path, m.failSuffix) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied"}}`))
		return
	}
	switch {
	case strings.HasSuffix(req.URL.Path, "/keys"):
		key := base64.StdEncoding.EncodeToString([]byte(`{"type":"service_account"}`))
		_, _ = w.Write([]byte(`{"name":"key1","privateKeyData":"` + key + `"}`))
	case strings.HasSuffix(req.URL.Path, ":getIamPolicy"):
		_, _ = w.Write([]byte(`{"version":1,"etag":"abc","bindings":[{"role":"roles/viewer","members":["user:a@example.com"]}]}`))
	default:
		_, _ = w.Write([]byte(`{}`))
	}
}

func (m *iamMock) paths() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var p []string
	for _, r := range m.requests {
		p = append(p, r.Method+" "+r.Host+r.Path)
	}
	return p
}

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

// runCmd executes cmd (a command in this package) with args against the
// mock server, from a temporary working directory because "iam create"
// writes the service account key file to the current directory.
func runCmd(t *testing.T, h http.Handler, cmd *cobra.Command, args ...string) (stdout string, err error) {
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
		Token:       "test-token",
		ProjectID:   "test-project",
		TokenCheck:  true,
		PrintOutput: true,
	})

	for _, c := range []*cobra.Command{Cmd, CallCmd, WidCmd} {
		resetFlags(c)
	}
	name, projectID, roleType, generateName = "", "", "", false
	namespace, kubernetesServiceAccount, googleServiceAccount = "apigee", "", ""

	cmd.SetArgs(args)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var errBuf strings.Builder
	cmd.SetErr(&errBuf)
	cmd.SetOut(&errBuf)
	err = cmd.Execute()

	_ = w.Close()
	os.Stdout = origStdout
	out, _ := io.ReadAll(r)
	clilog.Init(false, false, true, true)
	return string(out), err
}

// chdir changes to dir for the duration of the test.
func chdir(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

func TestCmdIamCreate(t *testing.T) {
	chdir(t, t.TempDir())
	mock := &iamMock{}
	_, err := runCmd(t, mock, Cmd, "create", "--prj", "my-proj", "--name", "sa1", "--role", "sync")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	want := []string{
		"POST iam.googleapis.com/v1/projects/my-proj/serviceAccounts",
		"POST iam.googleapis.com/v1/projects/my-proj/serviceAccounts/sa1@my-proj.iam.gserviceaccount.com/keys",
		"POST cloudresourcemanager.googleapis.com/v1/projects/my-proj:getIamPolicy",
		"POST cloudresourcemanager.googleapis.com/v1beta1/projects/my-proj:setIamPolicy",
	}
	got := mock.paths()
	if len(got) != len(want) {
		t.Fatalf("requests = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("request %d = %s, want %s", i, got[i], want[i])
		}
	}
	for _, r := range mock.requests {
		if r.Auth != "Bearer test-token" {
			t.Errorf("auth header = %q on %s", r.Auth, r.Path)
		}
	}

	var sa map[string]interface{}
	if err := json.Unmarshal([]byte(mock.requests[0].Body), &sa); err != nil {
		t.Fatalf("service account body is not JSON: %v", err)
	}
	if sa["accountId"] != "sa1" {
		t.Errorf("accountId = %v, want sa1", sa["accountId"])
	}

	// The policy is wrapped as {"policy":{"bindings":[...]}}.
	var raw struct {
		Policy struct {
			Bindings []struct {
				Role    string   `json:"role"`
				Members []string `json:"members"`
			} `json:"bindings"`
		} `json:"policy"`
	}
	if err := json.Unmarshal([]byte(mock.requests[3].Body), &raw); err != nil {
		t.Fatalf("setIamPolicy body is not JSON: %v", err)
	}
	bindings := raw.Policy.Bindings
	if len(bindings) != 2 {
		t.Fatalf("bindings = %+v, want existing binding plus new one", bindings)
	}
	if bindings[1].Role != "roles/apigee.synchronizerManager" ||
		len(bindings[1].Members) != 1 ||
		bindings[1].Members[0] != "serviceAccount:sa1@my-proj.iam.gserviceaccount.com" {
		t.Errorf("new binding = %+v", bindings[1])
	}

	keyFile, err := os.ReadFile("my-proj-sa1.json")
	if err != nil {
		t.Fatalf("key file not written: %v", err)
	}
	if string(keyFile) != `{"type":"service_account"}` {
		t.Errorf("key file = %q", keyFile)
	}
}

func TestCmdIamCreateMartSkipsPolicy(t *testing.T) {
	chdir(t, t.TempDir())
	mock := &iamMock{}
	if _, err := runCmd(t, mock, Cmd, "create", "--prj", "my-proj", "--name", "sa1", "--role", "mart"); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if got := mock.paths(); len(got) != 2 {
		t.Errorf("mart role should only create account and key, got %v", got)
	}
}

func TestCmdIamCreateAllRole(t *testing.T) {
	chdir(t, t.TempDir())
	mock := &iamMock{}
	if _, err := runCmd(t, mock, Cmd, "create", "--prj", "my-proj", "--name", "sa1", "--role", "all"); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if len(mock.requests) != 4 {
		t.Fatalf("expected 4 requests, got %v", mock.paths())
	}
	// 1 existing binding + 7 role bindings for the "all" role.
	if n := strings.Count(mock.requests[3].Body, "\"role\""); n != 8 {
		t.Errorf("role bindings = %d, want 8; body: %s", n, mock.requests[3].Body)
	}
}

func TestCmdIamCreateGeneratedName(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	mock := &iamMock{}
	if _, err := runCmd(t, mock, Cmd, "create", "--prj", "my-proj", "--gen", "--role", "mart"); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "my-proj-apigee-mart-*.json"))
	if len(files) != 1 {
		t.Fatalf("expected one generated key file, got %v", files)
	}
	var sa map[string]interface{}
	if err := json.Unmarshal([]byte(mock.requests[0].Body), &sa); err != nil {
		t.Fatalf("service account body is not JSON: %v", err)
	}
	id, _ := sa["accountId"].(string)
	if !strings.HasPrefix(id, "apigee-mart-") || len(id) != len("apigee-mart-")+7 {
		t.Errorf("accountId = %q", id)
	}
}

func TestCmdIamCreateValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"missing prj", []string{"create", "--name", "sa1", "--role", "sync"}},
		{"missing role", []string{"create", "--prj", "p", "--name", "sa1"}},
		{"missing name and gen", []string{"create", "--prj", "p", "--role", "sync"}},
		{"invalid role", []string{"create", "--prj", "p", "--name", "sa1", "--role", "bogus"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			chdir(t, t.TempDir())
			mock := &iamMock{}
			if _, err := runCmd(t, mock, Cmd, tc.args...); err == nil {
				t.Fatal("expected error")
			}
			if len(mock.requests) != 0 {
				t.Errorf("no request expected, got %v", mock.paths())
			}
		})
	}
}

func TestCmdIamCreateServerError(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	mock := &iamMock{failSuffix: "/serviceAccounts"}
	if _, err := runCmd(t, mock, Cmd, "create", "--prj", "my-proj", "--name", "sa1", "--role", "sync"); err == nil {
		t.Fatal("expected error for 403 response")
	}
	if got := mock.paths(); len(got) != 1 {
		t.Errorf("expected processing to stop after first request, got %v", got)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*.json")); len(files) != 0 {
		t.Errorf("no key file expected, got %v", files)
	}
}

func TestCmdIamAddWid(t *testing.T) {
	mock := &iamMock{}
	_, err := runCmd(t, mock, WidCmd, "--prj", "my-proj", "--ksa", "ksa1", "--gsa", "gsa1", "--namespace", "ns1")
	if err != nil {
		t.Fatalf("addwid failed: %v", err)
	}
	if len(mock.requests) != 1 {
		t.Fatalf("expected 1 request, got %v", mock.paths())
	}
	req := mock.requests[0]
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Host != "cloudresourcemanager.googleapis.com" || req.Path != "/v1beta1/projects/my-proj:setIamPolicy" {
		t.Errorf("request = %s%s", req.Host, req.Path)
	}
	if !strings.Contains(req.Body, "roles/iam.workloadIdentityUser") ||
		!strings.Contains(req.Body, "serviceAccount:my-proj.svc.id.goog[ns1/ksa1]") {
		t.Errorf("unexpected body: %s", req.Body)
	}
}

func TestCmdIamAddWidMissingRequiredFlags(t *testing.T) {
	mock := &iamMock{}
	if _, err := runCmd(t, mock, WidCmd, "--prj", "my-proj", "--ksa", "ksa1"); err == nil {
		t.Fatal("expected error for missing --gsa")
	}
	if len(mock.requests) != 0 {
		t.Errorf("no request expected, got %v", mock.paths())
	}
}

func TestCmdIamAddWidServerError(t *testing.T) {
	mock := &iamMock{failSuffix: ":setIamPolicy"}
	if _, err := runCmd(t, mock, WidCmd, "--prj", "my-proj", "--ksa", "k", "--gsa", "g"); err == nil {
		t.Fatal("expected error for 403 response")
	}
}
