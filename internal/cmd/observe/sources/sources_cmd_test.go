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

package sources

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

const obsBase = "/v1alpha/projects/test-project/locations/us-central1"

type recordedRequest struct {
	Method string
	Path   string
	Query  string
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

// rewriteTransport redirects requests for the fixed API Observe host to the
// mock server, because GetAPIObserveURL has no base URL override.
type rewriteTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (rt rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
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

// runCmd executes a subcommand through the command tree and returns stdout.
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

	for _, c := range ObservationSourceCmd.Commands() {
		resetFlags(c)
	}
	resetFlags(ObservationSourceCmd)
	observationSourceId, pscConfig, pageToken, pageSize = "", map[string]string{}, "", -1

	ObservationSourceCmd.SetArgs(args)
	ObservationSourceCmd.SilenceUsage = true
	ObservationSourceCmd.SilenceErrors = true
	var errBuf strings.Builder
	ObservationSourceCmd.SetErr(&errBuf)
	ObservationSourceCmd.SetOut(&errBuf)
	err = ObservationSourceCmd.Execute()

	_ = w.Close()
	os.Stdout = origStdout
	out, _ := io.ReadAll(r)
	clilog.Init(false, false, true, true)
	return string(out), err
}

func TestCmdSourceCreate(t *testing.T) {
	rec := &recorder{response: `{"name":"operations/1"}`}
	out, err := runCmd(t, rec, "create", "--region", "us-central1",
		"--id", "src1", "--psc-config", "network=projects/p/global/networks/n,subnetwork=projects/p/regions/r/subnetworks/s")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.Method)
	}
	if req.Path != obsBase+"/observationSources" {
		t.Errorf("path = %s", req.Path)
	}
	if req.Query != "observationSourceId=src1" {
		t.Errorf("query = %s", req.Query)
	}
	if req.Auth != "Bearer test-token" {
		t.Errorf("auth header = %q", req.Auth)
	}
	var body struct {
		Gclb struct {
			Psc map[string]string `json:"pscNetworkConfigs"`
		} `json:"gclbObservationSource"`
	}
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		t.Fatalf("request body is not JSON: %v: %s", err, req.Body)
	}
	if body.Gclb.Psc["network"] != "projects/p/global/networks/n" ||
		body.Gclb.Psc["subnetwork"] != "projects/p/regions/r/subnetworks/s" {
		t.Errorf("pscNetworkConfigs = %v", body.Gclb.Psc)
	}
	if !strings.Contains(out, "operations/1") {
		t.Errorf("stdout missing response body: %q", out)
	}
}

func TestCmdSourceCreateMissingID(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "create", "--region", "us-central1"); err == nil {
		t.Fatal("expected error for missing --id")
	}
	if len(rec.requests) != 0 {
		t.Errorf("no request expected, got %+v", rec.requests)
	}
}

func TestCmdSourceGet(t *testing.T) {
	rec := &recorder{response: `{"name":"src1","state":"ACTIVE"}`}
	out, err := runCmd(t, rec, "get", "--region", "us-central1", "--id", "src1")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != obsBase+"/observationSources/src1" {
		t.Errorf("path = %s", req.Path)
	}
	if !strings.Contains(out, `"state": "ACTIVE"`) {
		t.Errorf("stdout missing pretty-printed response: %q", out)
	}
}

func TestCmdSourceGetNotFound(t *testing.T) {
	rec := &recorder{status: http.StatusNotFound, response: `{"error":{"code":404}}`}
	if _, err := runCmd(t, rec, "get", "--region", "us-central1", "--id", "nope"); err == nil {
		t.Fatal("expected error for 404 response")
	}
	rec.only(t)
}

func TestCmdSourceDelete(t *testing.T) {
	rec := &recorder{response: `{}`}
	if _, err := runCmd(t, rec, "delete", "--region", "us-central1", "--id", "src1"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", req.Method)
	}
	if req.Path != obsBase+"/observationSources/src1" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestCmdSourceList(t *testing.T) {
	rec := &recorder{response: `{"observationSources":[{"name":"src1"},{"name":"src2"}]}`}
	out, err := runCmd(t, rec, "list", "--region", "us-central1",
		"--page-size", "10", "--page-token", "tok")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	req := rec.only(t)
	if req.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", req.Method)
	}
	if req.Path != obsBase+"/observationSources" {
		t.Errorf("path = %s", req.Path)
	}
	q, _ := url.ParseQuery(req.Query)
	if q.Get("pageSize") != "10" || q.Get("pageToken") != "tok" {
		t.Errorf("query = %s", req.Query)
	}
	if !strings.Contains(out, "src2") {
		t.Errorf("stdout missing response body: %q", out)
	}
}

func TestCmdSourceListServerError(t *testing.T) {
	rec := &recorder{status: http.StatusInternalServerError, response: `{"error":{"code":500}}`}
	if _, err := runCmd(t, rec, "list", "--region", "us-central1"); err == nil {
		t.Fatal("expected error for 500 response")
	}
}
