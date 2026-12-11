package apiclient

import (
	"archive/zip"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"internal/clilog"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func unitSetup() {
	clilog.Init(false, false, true, true)
	NewApigeeClient(ApigeeClientOptions{NoOutput: true, NoWarnings: true})
}

func TestUnitGetErrorMessage(t *testing.T) {
	unitSetup()
	tests := []struct {
		code int
		want string
	}{
		{400, "Bad Request - malformed request syntax"},
		{401, "Unauthorized - the client must authenticate itself"},
		{403, "Forbidden - the client does not have access rights"},
		{404, "Not found - the server cannot find the requested resource"},
		{405, "Method Not Allowed - the request method is not supported by the target resource"},
		{409, "Conflict - request conflicts with the current state of the server"},
		{415, "Unsupported media type - media format of the requested data is not supported by the server"},
		{429, "Too Many Request - user has sent too many requests"},
		{500, "Internal server error"},
		{501, "Not Implemented - request method is not supported by the server"},
		{502, "Bad Gateway"},
		{503, "Service Unavaliable - the server is not ready to handle the request"},
		{418, "unknown error"},
		{0, "unknown error"},
		{-1, "unknown error"},
	}
	for _, tt := range tests {
		if got := getErrorMessage(tt.code); got != tt.want {
			t.Errorf("getErrorMessage(%d) = %q, want %q", tt.code, got, tt.want)
		}
	}
}

func TestPrettifyJSON(t *testing.T) {
	unitSetup()
	t.Run("valid", func(t *testing.T) {
		got, err := PrettifyJSON([]byte(`{"a":1,"b":[1,2]}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := "{\n\t\"a\": 1,\n\t\"b\": [\n\t\t1,\n\t\t2\n\t]\n}"
		if string(got) != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("empty object", func(t *testing.T) {
		got, err := PrettifyJSON([]byte(`{}`))
		if err != nil || string(got) != "{}" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("invalid", func(t *testing.T) {
		got, err := PrettifyJSON([]byte(`{"a":`))
		if err == nil {
			t.Error("expected error")
		}
		if got != nil {
			t.Errorf("expected nil result, got %q", got)
		}
	})
	t.Run("not json", func(t *testing.T) {
		if _, err := PrettifyJSON([]byte(`not json`)); err == nil {
			t.Error("expected error")
		}
	})
}

func TestGetRequest(t *testing.T) {
	unitSetup()
	url := "https://example.com/path"
	tests := []struct {
		method   string
		wantHTTP string
		body     string
	}{
		{"DELETE", http.MethodDelete, ""},
		{"PUT", http.MethodPut, "put-body"},
		{"PATCH", http.MethodPatch, "patch-body"},
		{"POST", http.MethodPost, "post-body"},
	}
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			req, err := getRequest([]string{url, tt.body, tt.method})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if req.Method != tt.wantHTTP {
				t.Errorf("method = %s, want %s", req.Method, tt.wantHTTP)
			}
			if req.URL.String() != url {
				t.Errorf("url = %s, want %s", req.URL, url)
			}
			if tt.method == "DELETE" {
				if req.Body != nil && req.Body != http.NoBody {
					t.Error("DELETE should have no body")
				}
				return
			}
			b, _ := io.ReadAll(req.Body)
			if string(b) != tt.body {
				t.Errorf("body = %q, want %q", b, tt.body)
			}
		})
	}

	t.Run("unsupported", func(t *testing.T) {
		req, err := getRequest([]string{url, "", "GET"})
		if err == nil || req != nil {
			t.Errorf("expected nil request and error, got %v, %v", req, err)
		}
		if err != nil && err.Error() != "unsupported method" {
			t.Errorf("err = %q", err)
		}
	})
	t.Run("invalid url", func(t *testing.T) {
		if _, err := getRequest([]string{"://bad", "", "DELETE"}); err == nil {
			t.Error("expected error for invalid URL")
		}
	})
}

func TestGetApigeeBaseURL(t *testing.T) {
	unitSetup()
	origAPI, origRegion, origOverride := options.Api, options.Region, baseURLOverride
	defer func() {
		options.Api, options.Region, baseURLOverride = origAPI, origRegion, origOverride
	}()
	baseURLOverride = ""

	tests := []struct {
		name   string
		api    API
		region string
		want   string
	}{
		{"prod", PROD, "", baseURL},
		{"staging", STAGING, "", baseStagingURL},
		{"autopush", AUTOPUSH, "", baseAutoURL},
		{"default", "", "", baseURL},
		{"unknown", API("other"), "", baseURL},
		{"region", PROD, "us", "https://us-apigee.googleapis.com/v1/organizations/"},
		{"region overrides staging", STAGING, "eu", "https://eu-apigee.googleapis.com/v1/organizations/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options.Api, options.Region = tt.api, tt.region
			if got := GetApigeeBaseURL(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSetApigeeOrg(t *testing.T) {
	unitSetup()
	origOrg, origProject := options.Org, options.ProjectID
	defer func() { options.Org, options.ProjectID = origOrg, origProject }()

	options.Org, options.ProjectID = "", ""
	if err := SetApigeeOrg(""); err == nil {
		t.Error("expected error when org empty and unset")
	}
	if err := SetApigeeOrg("my-org"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := GetApigeeOrg(); got != "my-org" {
		t.Errorf("GetApigeeOrg = %q", got)
	}
	if options.ProjectID != "my-org" {
		t.Errorf("ProjectID = %q, want my-org", options.ProjectID)
	}
	// empty arg with org already set is a no-op
	if err := SetApigeeOrg(""); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if got := GetApigeeOrg(); got != "my-org" {
		t.Errorf("org changed to %q", got)
	}
	// existing ProjectID is preserved
	options.ProjectID = "proj"
	_ = SetApigeeOrg("other-org")
	if GetApigeeOrg() != "other-org" || options.ProjectID != "proj" {
		t.Errorf("org=%q project=%q", GetApigeeOrg(), options.ProjectID)
	}
}

func TestSetAPIAndGetAPI(t *testing.T) {
	unitSetup()
	orig := options.Api
	defer func() { options.Api = orig }()

	SetAPI(STAGING)
	if GetAPI() != STAGING {
		t.Errorf("GetAPI = %q", GetAPI())
	}
	SetAPI("")
	if GetAPI() != PROD {
		t.Errorf("empty should default to prod, got %q", GetAPI())
	}
}

func TestAPISet(t *testing.T) {
	unitSetup()
	for _, v := range []string{"prod", "staging", "autopush"} {
		var a API
		if err := a.Set(v); err != nil {
			t.Errorf("Set(%q) error: %v", v, err)
		}
		if a.String() != v {
			t.Errorf("String() = %q, want %q", a.String(), v)
		}
	}
	for _, v := range []string{"", "PROD", "dev", "production"} {
		a := API("prod")
		if err := a.Set(v); err == nil {
			t.Errorf("Set(%q) expected error", v)
		}
		if a != PROD {
			t.Errorf("value changed after failed Set(%q): %q", v, a)
		}
	}
	var a API
	if a.Type() != "api" {
		t.Errorf("Type() = %q", a.Type())
	}
}

func TestDryRun(t *testing.T) {
	unitSetup()
	t.Setenv("APIGEECLI_DRYRUN", "")
	if DryRun() {
		t.Error("DryRun should be false when env var empty")
	}
	t.Setenv("APIGEECLI_DRYRUN", "true")
	if !DryRun() {
		t.Error("DryRun should be true when env var set")
	}
}

func TestSetBaseURL(t *testing.T) {
	unitSetup()
	origOverride, origRegion := baseURLOverride, options.Region
	defer func() { baseURLOverride, options.Region = origOverride, origRegion }()

	options.Region = ""
	SetApigeeBaseURL("http://localhost:1234/")
	if got := GetApigeeBaseURL(); got != "http://localhost:1234/" {
		t.Errorf("override not applied: %q", got)
	}
	// override wins over region
	options.Region = "us"
	if got := GetApigeeBaseURL(); got != "http://localhost:1234/" {
		t.Errorf("override should beat region: %q", got)
	}
	options.Region = ""
	SetApigeeBaseURL("")
	SetAPI(PROD)
	if got := GetApigeeBaseURL(); got != baseURL {
		t.Errorf("restore failed: %q", got)
	}
}

func TestSetRegistryBaseURL(t *testing.T) {
	unitSetup()
	origOverride := registryURLOverride
	defer func() { registryURLOverride = origOverride }()

	// Default: uses the format string
	options.ProjectID = "my-proj"
	options.Region = "us-central1"
	SetRegistryBaseURL("")
	got := GetApigeeRegistryURL()
	if got != "https://apihub.googleapis.com/v1/projects/my-proj/locations/us-central1" {
		t.Errorf("default registry URL wrong: %q", got)
	}

	// Override replaces the computed URL
	SetRegistryBaseURL("http://localhost:9999/registry")
	got = GetApigeeRegistryURL()
	if got != "http://localhost:9999/registry" {
		t.Errorf("override not applied: %q", got)
	}

	// Clear override restores default
	SetRegistryBaseURL("")
	got = GetApigeeRegistryURL()
	if got != "https://apihub.googleapis.com/v1/projects/my-proj/locations/us-central1" {
		t.Errorf("restore failed: %q", got)
	}
}

func TestSetHTTPClient(t *testing.T) {
	unitSetup()
	origClient := ApigeeAPIClient
	defer func() { ApigeeAPIClient = origClient }()

	// Inject a custom client
	customClient := &http.Client{}
	SetHTTPClient(customClient)
	if ApigeeAPIClient == nil {
		t.Fatal("ApigeeAPIClient should not be nil after SetHTTPClient")
	}
	if ApigeeAPIClient.client != customClient {
		t.Error("injected client not stored")
	}

	// GetHttpClient should preserve the injected client
	err := GetHttpClient()
	if err != nil {
		t.Fatalf("GetHttpClient error: %v", err)
	}
	if ApigeeAPIClient.client != customClient {
		t.Error("GetHttpClient replaced injected client")
	}

	// Setting nil clears the client
	SetHTTPClient(nil)
	if ApigeeAPIClient != nil {
		t.Error("ApigeeAPIClient should be nil after SetHTTPClient(nil)")
	}

	// After clearing, GetHttpClient creates a new one
	err = GetHttpClient()
	if err != nil {
		t.Fatalf("GetHttpClient error after clear: %v", err)
	}
	if ApigeeAPIClient == nil {
		t.Error("ApigeeAPIClient should be non-nil after GetHttpClient")
	}
}

func TestDoerInterface(t *testing.T) {
	var _ Doer = &RateLimitedHTTPClient{}
}

// ---- helpers for HTTP / file tests ----

// setupMock starts a test server, injects its client, sets a fake token and
// restores global state on cleanup.
func setupMock(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	unitSetup()
	srv := httptest.NewServer(h)
	origClient := ApigeeAPIClient
	origOpts := *options
	origBase := baseURLOverride
	ApigeeAPIClient = &RateLimitedHTTPClient{client: srv.Client(), Ratelimiter: noAPIRateLimit}
	options.Token = "test-token"
	t.Setenv("APIGEECLI_DRYRUN", "")
	t.Cleanup(func() {
		srv.Close()
		ApigeeAPIClient = origClient
		*options = origOpts
		baseURLOverride = origBase
	})
	return srv
}

func writeTestZip(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create("apiproxy/test.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("<APIProxy/>"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

// ---- HttpClient ----

func TestHttpClientMethods(t *testing.T) {
	var gotMethod, gotAuth, gotCT, gotBody string
	srv := setupMock(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	tests := []struct {
		name       string
		params     []string
		wantMethod string
		wantBody   string
		wantCT     string
	}{
		{"get", []string{srv.URL}, "GET", "", "application/json"},
		{"post two params", []string{srv.URL, `{"a":1}`}, "POST", `{"a":1}`, "application/json"},
		{"post non-json", []string{srv.URL, "plain"}, "POST", "plain", "application/json"},
		{"post explicit", []string{srv.URL, "x", "POST"}, "POST", "x", "application/json"},
		{"put", []string{srv.URL, "x", "PUT"}, "PUT", "x", "application/json"},
		{"patch", []string{srv.URL, "x", "PATCH"}, "PATCH", "x", "application/json"},
		{"delete", []string{srv.URL, "", "DELETE"}, "DELETE", "", "application/json"},
		{"content type", []string{srv.URL, "x", "POST", "text/plain"}, "POST", "x", "text/plain"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotMethod, gotAuth, gotCT, gotBody = "", "", "", ""
			resp, err := HttpClient(tt.params...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(resp) != `{"ok":true}` {
				t.Errorf("unexpected response %q", resp)
			}
			if gotMethod != tt.wantMethod {
				t.Errorf("method = %q, want %q", gotMethod, tt.wantMethod)
			}
			if gotAuth != "Bearer test-token" {
				t.Errorf("auth = %q", gotAuth)
			}
			if gotCT != tt.wantCT {
				t.Errorf("content-type = %q, want %q", gotCT, tt.wantCT)
			}
			if gotBody != tt.wantBody {
				t.Errorf("body = %q, want %q", gotBody, tt.wantBody)
			}
		})
	}
}

func TestHttpClientErrors(t *testing.T) {
	srv := setupMock(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"nope"}`, http.StatusNotFound)
	})

	t.Run("no params", func(t *testing.T) {
		if _, err := HttpClient(); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("too many params", func(t *testing.T) {
		if _, err := HttpClient("a", "b", "c", "d", "e"); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("unsupported method", func(t *testing.T) {
		if _, err := HttpClient(srv.URL, "", "TRACE"); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("invalid url", func(t *testing.T) {
		if _, err := HttpClient("http://[::1"); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("connection refused", func(t *testing.T) {
		if _, err := HttpClient("http://127.0.0.1:1/x"); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("404", func(t *testing.T) {
		body, err := HttpClient(srv.URL)
		if err == nil || !strings.Contains(err.Error(), "Not found") {
			t.Errorf("expected not found error, got %v", err)
		}
		if body != nil {
			t.Errorf("expected nil body, got %q", body)
		}
	})
	t.Run("dry run", func(t *testing.T) {
		t.Setenv("APIGEECLI_DRYRUN", "1")
		body, err := HttpClient(srv.URL)
		if err != nil || body != nil {
			t.Errorf("got %q, %v", body, err)
		}
	})
}

// ---- handleResponse / SetAuthHeader / PrettyPrint ----

func TestHandleResponse(t *testing.T) {
	unitSetup()
	mk := func(code int, ct, body string) *http.Response {
		h := http.Header{}
		if ct != "" {
			h.Set("Content-Type", ct)
		}
		return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body))}
	}

	t.Run("nil", func(t *testing.T) {
		b, err := handleResponse(nil)
		if b != nil || err != nil {
			t.Errorf("got %q, %v", b, err)
		}
	})
	for _, code := range []int{200, 201, 204, 302, 399} {
		b, err := handleResponse(mk(code, "text/plain", "hi"))
		if err != nil || string(b) != "hi" {
			t.Errorf("code %d: got %q, %v", code, b, err)
		}
	}
	for _, code := range []int{400, 401, 403, 404, 405, 409, 415, 429, 500, 501, 502, 503, 418} {
		b, err := handleResponse(mk(code, "application/json", `{"e":1}`))
		if err == nil {
			t.Errorf("code %d: expected error", code)
		}
		if err != nil && err.Error() != getErrorMessage(code) {
			t.Errorf("code %d: error = %q", code, err.Error())
		}
		if b != nil {
			t.Errorf("code %d: expected nil body", code)
		}
	}
	t.Run("json body", func(t *testing.T) {
		b, err := handleResponse(mk(200, "application/json", `{"a":1}`))
		if err != nil || string(b) != `{"a":1}` {
			t.Errorf("got %q, %v", b, err)
		}
	})
	t.Run("invalid json body", func(t *testing.T) {
		_, err := handleResponse(mk(200, "application/json", `{bad`))
		if err == nil {
			t.Error("expected error from PrettyPrint on invalid json")
		}
	})
}

func TestPrettyPrint(t *testing.T) {
	unitSetup()
	origEnable := GetCmdPrintHttpResponseSetting()
	origClient := ClientPrintHttpResponse.Get()
	defer func() {
		if origEnable {
			EnableCmdPrintHttpResponse()
		} else {
			DisableCmdPrintHttpResponse()
		}
		ClientPrintHttpResponse.Set(origClient)
	}()

	EnableCmdPrintHttpResponse()
	ClientPrintHttpResponse.Set(true)

	if err := PrettyPrint("application/json", []byte(`{"a":1}`)); err != nil {
		t.Errorf("valid json: %v", err)
	}
	if err := PrettyPrint("application/json", []byte(`{bad`)); err == nil {
		t.Error("invalid json: expected error")
	}
	if err := PrettyPrint("application/json", nil); err != nil {
		t.Errorf("empty body: %v", err)
	}
	if err := PrettyPrint("text/plain", []byte(`{bad`)); err != nil {
		t.Errorf("non-json: %v", err)
	}

	ClientPrintHttpResponse.Set(false)
	if err := PrettyPrint("application/json", []byte(`{bad`)); err != nil {
		t.Errorf("client print disabled: %v", err)
	}
	ClientPrintHttpResponse.Set(true)
	DisableCmdPrintHttpResponse()
	if err := PrettyPrint("application/json", []byte(`{bad`)); err != nil {
		t.Errorf("cmd print disabled: %v", err)
	}
}

func TestSetAuthHeader(t *testing.T) {
	unitSetup()
	orig := options.Token
	defer func() { options.Token = orig }()

	SetApigeeToken("abc123")
	req, _ := http.NewRequest("GET", "http://example.com", nil)
	got, err := SetAuthHeader(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h := got.Header.Get("Authorization"); h != "Bearer abc123" {
		t.Errorf("Authorization = %q", h)
	}
}

func TestPrintHeaders(t *testing.T) {
	unitSetup()
	printHeaders(http.Header{"A": {"1", "2"}, "B": {"3"}})
	printHeaders(nil)
}

// ---- PostHttpZip / PostHttpOctet ----

func TestPostHttpZip(t *testing.T) {
	var gotMethod, gotAuth, gotCT string
	var gotLen int
	srv := setupMock(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotLen = len(b)
		w.WriteHeader(http.StatusOK)
	})
	zipPath := filepath.Join(t.TempDir(), "a.zip")
	writeTestZip(t, zipPath)

	t.Run("with auth", func(t *testing.T) {
		err := PostHttpZip(true, "PUT", srv.URL, map[string]string{"Content-Type": "application/zip"}, zipPath)
		if err != nil {
			t.Fatal(err)
		}
		if gotMethod != "PUT" || gotAuth != "Bearer test-token" || gotCT != "application/zip" || gotLen == 0 {
			t.Errorf("method=%q auth=%q ct=%q len=%d", gotMethod, gotAuth, gotCT, gotLen)
		}
	})
	t.Run("without auth", func(t *testing.T) {
		gotAuth = "unset"
		if err := PostHttpZip(false, "POST", srv.URL, nil, zipPath); err != nil {
			t.Fatal(err)
		}
		if gotAuth != "" {
			t.Errorf("auth header should be absent, got %q", gotAuth)
		}
	})
	t.Run("missing file", func(t *testing.T) {
		if err := PostHttpZip(true, "POST", srv.URL, nil, filepath.Join(t.TempDir(), "none.zip")); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("bad url", func(t *testing.T) {
		if err := PostHttpZip(true, "POST", "http://[::1", nil, zipPath); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("connection refused", func(t *testing.T) {
		if err := PostHttpZip(true, "POST", "http://127.0.0.1:1/", nil, zipPath); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("dry run", func(t *testing.T) {
		t.Setenv("APIGEECLI_DRYRUN", "1")
		if err := PostHttpZip(true, "POST", srv.URL, nil, zipPath); err != nil {
			t.Error(err)
		}
	})
}

func TestPostHttpOctet(t *testing.T) {
	var gotMethod, gotCT, gotFileField string
	status := http.StatusOK
	srv := setupMock(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotCT = r.Header.Get("Content-Type")
		if err := r.ParseMultipartForm(1 << 20); err == nil {
			for k := range r.MultipartForm.File {
				gotFileField = k
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte("done"))
	})
	file := filepath.Join(t.TempDir(), "res.txt")
	if err := os.WriteFile(file, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("post", func(t *testing.T) {
		body, err := PostHttpOctet(false, srv.URL, map[string]string{"file": file})
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "done" || gotMethod != "POST" || gotFileField != "file" || !strings.HasPrefix(gotCT, "multipart/form-data") {
			t.Errorf("body=%q method=%q field=%q ct=%q", body, gotMethod, gotFileField, gotCT)
		}
	})
	t.Run("put", func(t *testing.T) {
		if _, err := PostHttpOctet(true, srv.URL, map[string]string{"file": file}); err != nil {
			t.Fatal(err)
		}
		if gotMethod != "PUT" {
			t.Errorf("method = %q", gotMethod)
		}
	})
	t.Run("server error", func(t *testing.T) {
		status = http.StatusInternalServerError
		defer func() { status = http.StatusOK }()
		if _, err := PostHttpOctet(false, srv.URL, map[string]string{"file": file}); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("missing file", func(t *testing.T) {
		if _, err := PostHttpOctet(false, srv.URL, map[string]string{"file": "/no/such/file"}); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("bad url", func(t *testing.T) {
		if _, err := PostHttpOctet(false, "http://[::1", map[string]string{"file": file}); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("connection refused", func(t *testing.T) {
		if _, err := PostHttpOctet(false, "http://127.0.0.1:1/", map[string]string{"file": file}); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("dry run", func(t *testing.T) {
		t.Setenv("APIGEECLI_DRYRUN", "1")
		b, err := PostHttpOctet(false, srv.URL, map[string]string{"file": file})
		if b != nil || err != nil {
			t.Errorf("got %q, %v", b, err)
		}
	})
}

// ---- DownloadFile / DownloadResource ----

func TestDownloadFile(t *testing.T) {
	var gotAuth string
	status := http.StatusOK
	srv := setupMock(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(status)
		_, _ = w.Write([]byte("content"))
	})

	t.Run("auth", func(t *testing.T) {
		resp, err := DownloadFile(srv.URL, true)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if string(b) != "content" || gotAuth != "Bearer test-token" {
			t.Errorf("body=%q auth=%q", b, gotAuth)
		}
	})
	t.Run("no auth", func(t *testing.T) {
		gotAuth = "unset"
		resp, err := DownloadFile(srv.URL, false)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if gotAuth != "" {
			t.Errorf("auth = %q", gotAuth)
		}
	})
	t.Run("error status", func(t *testing.T) {
		status = http.StatusNotFound
		defer func() { status = http.StatusOK }()
		if _, err := DownloadFile(srv.URL, true); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("bad url", func(t *testing.T) {
		if _, err := DownloadFile("http://[::1", true); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("connection refused", func(t *testing.T) {
		if _, err := DownloadFile("http://127.0.0.1:1/", true); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("dry run", func(t *testing.T) {
		t.Setenv("APIGEECLI_DRYRUN", "1")
		resp, err := DownloadFile(srv.URL, true)
		if resp != nil || err != nil {
			t.Errorf("got %v, %v", resp, err)
		}
	})
}

func TestDownloadResourceMock(t *testing.T) {
	status := http.StatusOK
	srv := setupMock(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte("zipdata"))
	})

	// DownloadResource now applies filepath.Base, so files always land in CWD.
	origDir, _ := os.Getwd()
	dir := t.TempDir()
	os.Chdir(dir)
	defer os.Chdir(origDir)

	t.Run("zip", func(t *testing.T) {
		if err := DownloadResource(srv.URL, "proxy", ".zip", true); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile("proxy.zip")
		if err != nil || string(b) != "zipdata" {
			t.Errorf("got %q, %v", b, err)
		}
		os.Remove("proxy.zip")
	})
	t.Run("plain", func(t *testing.T) {
		if err := DownloadResource(srv.URL, "res.txt", "", false); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile("res.txt")
		if err != nil || string(b) != "zipdata" {
			t.Errorf("got %q, %v", b, err)
		}
		os.Remove("res.txt")
	})
	t.Run("server error", func(t *testing.T) {
		status = http.StatusInternalServerError
		defer func() { status = http.StatusOK }()
		if err := DownloadResource(srv.URL, "bad", "", true); err == nil {
			t.Error("expected error")
		}
		os.Remove("bad")
	})
	t.Run("traversal stripped", func(t *testing.T) {
		// filepath.Base strips directory components
		if err := DownloadResource(srv.URL, "../../../etc/evil", ".zip", true); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat("evil.zip"); os.IsNotExist(err) {
			t.Error("file should exist in CWD as evil.zip")
		}
		os.Remove("evil.zip")
	})
	t.Run("dry run", func(t *testing.T) {
		t.Setenv("APIGEECLI_DRYRUN", "1")
		if err := DownloadResource(srv.URL, "dry", "", true); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat("dry"); err == nil {
			t.Error("dry run should not create a file")
		}
	})
}

func TestRateLimitedDoAndGetHttpClient(t *testing.T) {
	unitSetup()
	origClient := ApigeeAPIClient
	origOpts := *options
	origRate := GetRate()
	defer func() {
		ApigeeAPIClient = origClient
		*options = origOpts
		SetRate(origRate)
	}()

	for _, r := range []Rate{None, ApigeeAPI, ApigeeAnalyticsAPI, Rate(99)} {
		ApigeeAPIClient = nil
		SetRate(r)
		if GetRate() != r {
			t.Errorf("rate not set")
		}
		if err := GetHttpClient(); err != nil {
			t.Fatal(err)
		}
		if ApigeeAPIClient == nil || ApigeeAPIClient.Ratelimiter == nil {
			t.Fatal("client not created")
		}
	}

	ApigeeAPIClient = nil
	SetProxyURL("http://127.0.0.1:3128")
	if GetProxyURL() != "http://127.0.0.1:3128" {
		t.Error("proxy url not set")
	}
	if err := GetHttpClient(); err != nil {
		t.Fatal(err)
	}
	if ApigeeAPIClient.client.Transport == nil {
		t.Error("expected proxy transport")
	}

	ApigeeAPIClient = nil
	SetProxyURL("http://bad host:99999\x7f")
	if err := GetHttpClient(); err == nil {
		t.Error("expected error for invalid proxy url")
	}

	// Do with a working server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	c := &RateLimitedHTTPClient{client: srv.Client(), Ratelimiter: noAPIRateLimit}
	req, _ := http.NewRequest("GET", srv.URL, nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	req, _ = http.NewRequest("GET", "http://127.0.0.1:1/", nil)
	if _, err := c.Do(req); err == nil {
		t.Error("expected connection error")
	}
}

// ---- bundles.go ----

func TestWriteByteArrayToFile(t *testing.T) {
	unitSetup()
	f := filepath.Join(t.TempDir(), "out.txt")

	if err := WriteByteArrayToFile(f, false, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := WriteByteArrayToFile(f, true, []byte(" world")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if string(b) != "hello world" {
		t.Errorf("append: got %q", b)
	}
	if err := WriteByteArrayToFile(f, false, []byte("new")); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(f)
	if string(b) != "new" {
		t.Errorf("truncate: got %q", b)
	}
	if err := WriteByteArrayToFile(filepath.Join(t.TempDir(), "no", "dir", "f"), false, nil); err == nil {
		t.Error("expected error for missing directory")
	}
}

func TestWriteArrayByteArrayToFile(t *testing.T) {
	unitSetup()
	f := filepath.Join(t.TempDir(), "arr.json")
	if err := WriteArrayByteArrayToFile(f, false, [][]byte{[]byte(`{"a":1}`), []byte(`{"b":2}`)}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if string(b) != `[{"a":1},{"b":2}]` {
		t.Errorf("got %q", b)
	}
	f2 := filepath.Join(t.TempDir(), "arr2.json")
	if err := WriteArrayByteArrayToFile(f2, true, nil); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(f2)
	if string(b) != "[]" {
		t.Errorf("got %q", b)
	}
	if err := WriteArrayByteArrayToFile(filepath.Join(t.TempDir(), "no", "dir", "f"), false, nil); err == nil {
		t.Error("expected error for missing directory")
	}
}

func TestReadArchiveAndReadBundle(t *testing.T) {
	unitSetup()
	dir := t.TempDir()
	good := filepath.Join(dir, "good.zip")
	writeTestZip(t, good)
	notZip := filepath.Join(dir, "bad.zip")
	_ = os.WriteFile(notZip, []byte("not a zip"), 0o644)
	wrongExt := filepath.Join(dir, "x.txt")
	_ = os.WriteFile(wrongExt, []byte("x"), 0o644)
	missing := filepath.Join(dir, "missing.zip")

	if b, err := ReadArchive(good); err != nil || len(b) == 0 {
		t.Errorf("good archive: %d bytes, %v", len(b), err)
	}
	for _, f := range []string{notZip, wrongExt, missing} {
		if b, err := ReadArchive(f); err == nil || b != nil {
			t.Errorf("ReadArchive(%s): expected error", f)
		}
		if err := ReadBundle(f); err == nil {
			t.Errorf("ReadBundle(%s): expected error", f)
		}
	}
	if err := ReadBundle(good); err != nil {
		t.Errorf("ReadBundle(good): %v", err)
	}
}

func TestFolderExists(t *testing.T) {
	if err := FolderExists(""); err != nil {
		t.Errorf("empty: %v", err)
	}
	if err := FolderExists(t.TempDir()); err != nil {
		t.Errorf("existing: %v", err)
	}
	if err := FolderExists(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("expected error")
	}
}

func TestImportBundle(t *testing.T) {
	var gotPath, gotName, gotAction, gotSpace, gotMethod string
	srv := setupMock(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotName = r.URL.Query().Get("name")
		gotAction = r.URL.Query().Get("action")
		gotSpace = r.URL.Query().Get("space")
		_, _ = w.Write([]byte(`{"name":"imported"}`))
	})
	SetApigeeBaseURL(srv.URL + "/v1/organizations/")
	SetApigeeOrg("myorg")

	zipPath := filepath.Join(t.TempDir(), "myproxy.zip")
	writeTestZip(t, zipPath)

	body, err := ImportBundle("apis", "", zipPath, "sp1")
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"name":"imported"}` {
		t.Errorf("body = %q", body)
	}
	if gotMethod != "POST" || gotPath != "/v1/organizations/myorg/apis" || gotName != "myproxy" || gotAction != "import" || gotSpace != "sp1" {
		t.Errorf("method=%q path=%q name=%q action=%q space=%q", gotMethod, gotPath, gotName, gotAction, gotSpace)
	}

	if _, err = ImportBundle("sharedflows", "explicit", zipPath, ""); err != nil {
		t.Fatal(err)
	}
	if gotName != "explicit" || gotSpace != "" {
		t.Errorf("name=%q space=%q", gotName, gotSpace)
	}

	if _, err = ImportBundle("apis", "x", filepath.Join(t.TempDir(), "missing.zip"), ""); err == nil {
		t.Error("expected error for missing bundle")
	}

	// async
	var wg sync.WaitGroup
	wg.Add(1)
	go ImportBundleAsync("apis", "async", zipPath, "", &wg)
	wg.Wait()

	// server failure
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	if _, err = ImportBundle("apis", "x", zipPath, ""); err == nil {
		t.Error("expected error for 400")
	}
}

func TestFetchBundle(t *testing.T) {
	var gotPath, gotFormat string
	srv := setupMock(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotFormat = r.URL.Query().Get("format")
		_, _ = w.Write([]byte("bundle-bytes"))
	})
	SetApigeeBaseURL(srv.URL + "/v1/organizations/")
	SetApigeeOrg("myorg")
	dir := t.TempDir()

	// DownloadResource now applies filepath.Base, so the bundle
	// lands in CWD. We chdir to a temp dir for this test.
	oldWd2, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(oldWd2)

	if err := FetchBundle("apis", "", "proxy1", "3", false); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/organizations/myorg/apis/proxy1/revisions/3" || gotFormat != "bundle" {
		t.Errorf("path=%q format=%q", gotPath, gotFormat)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "proxy1.zip")); err != nil || string(b) != "bundle-bytes" {
		t.Errorf("got %q, %v", b, err)
	}

	// all revisions + folder move
	outDir := filepath.Join(dir, "out")
	_ = os.Mkdir(outDir, 0o755)
	oldWd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWd) }()
	var wg sync.WaitGroup
	wg.Add(1)
	go FetchAsyncBundle("apis", outDir, "proxy2", "4", true, &wg)
	wg.Wait()
	matches, _ := filepath.Glob(filepath.Join(outDir, "proxy2*4.zip"))
	if len(matches) != 1 {
		t.Errorf("expected moved bundle in %s, got %v", outDir, matches)
	}
}

func TestGetAsyncEntity(t *testing.T) {
	srv := setupMock(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"n":"` + r.URL.Path + `"}`))
	})
	ClearEntityPayloadList()
	defer ClearEntityPayloadList()

	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, p := range []string{"/a", "/b", "/c"} {
		wg.Add(1)
		go GetAsyncEntity(srv.URL+p, &wg, &mu)
	}
	wg.Wait()
	if n := len(GetEntityPayloadList()); n != 3 {
		t.Errorf("payload list len = %d, want 3", n)
	}
	ClearEntityPayloadList()
	if n := len(GetEntityPayloadList()); n != 0 {
		t.Errorf("payload list len after clear = %d", n)
	}
}

// ---- options.go getters/setters ----

func TestOptionsAccessors(t *testing.T) {
	unitSetup()
	orig := *options
	origRate := GetRate()
	origCmd := GetCmdPrintHttpResponseSetting()
	defer func() {
		*options = orig
		SetRate(origRate)
		if origCmd {
			EnableCmdPrintHttpResponse()
		} else {
			DisableCmdPrintHttpResponse()
		}
	}()

	SetApigeeEnv("dev")
	if GetApigeeEnv() != "dev" {
		t.Error("env")
	}
	SetApigeeToken("tok")
	if GetApigeeToken() != "tok" {
		t.Error("token")
	}
	SetRegion("us-east1")
	if GetRegion() != "us-east1" {
		t.Error("region")
	}
	SetRegion("")
	if GetRegion() != "us-east1" {
		t.Error("empty region should not overwrite")
	}
	SetProjectID("proj")
	if GetProjectID() != "proj" {
		t.Error("project")
	}
	SetServiceAccount("/tmp/sa.json")
	if GetServiceAccount() != "/tmp/sa.json" {
		t.Error("service account")
	}
	SetServiceAccount("")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "/tmp/env-sa.json")
	if GetServiceAccount() != "/tmp/env-sa.json" {
		t.Error("service account from env")
	}

	options.TokenCheck, options.SkipCache, options.DebugLog = true, true, true
	if !TokenCheckEnabled() || !IsSkipCache() || !DebugEnabled() {
		t.Error("bool accessors")
	}

	SetPrintOutput(true)
	if !GetPrintOutput() {
		t.Error("print output")
	}
	SetNoOutput(true)
	if !GetNoOutput() {
		t.Error("no output")
	}
	options.NoWarnings = true
	if !GetNoWarnings() {
		t.Error("no warnings")
	}

	DisableCmdPrintHttpResponse()
	if GetCmdPrintHttpResponseSetting() {
		t.Error("cmd print should be disabled")
	}
	EnableCmdPrintHttpResponse()
	if !GetCmdPrintHttpResponseSetting() {
		t.Error("cmd print should be enabled")
	}

	ClientPrintHttpResponse.Set(false)
	if ClientPrintHttpResponse.Get() {
		t.Error("client print")
	}
	ClientPrintHttpResponse.Set(true)

	SetRate(ApigeeAPI)
	if GetRate() != ApigeeAPI {
		t.Error("rate")
	}

	if GetRegistryRegion() != "global" {
		t.Error("registry region")
	}
}

func TestAPIObserveAndRegistryURL(t *testing.T) {
	unitSetup()
	orig := *options
	origReg := registryURLOverride
	defer func() { *options = orig; registryURLOverride = origReg }()

	options.ProjectID = ""
	options.Org = "o1"
	options.Region = "us-central1"
	want := "https://apim.googleapis.com/v1alpha/projects/o1/locations/us-central1"
	if got := GetAPIObserveURL(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	options.ProjectID = ""
	registryURLOverride = ""
	want = "https://apihub.googleapis.com/v1/projects/o1/locations/us-central1"
	if got := GetApigeeRegistryURL(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestResetOptions(t *testing.T) {
	unitSetup()
	orig := *options
	defer func() { *options = orig }()

	ResetOptions(ApigeeClientOptions{Org: "o", Env: "e", Token: "t", ProjectID: "p", ServiceAccount: "s", Region: "r"})
	if options.Org != "o" || options.Env != "e" || options.Token != "t" || options.ProjectID != "p" ||
		options.ServiceAccount != "s" || options.Region != "r" {
		t.Errorf("options not reset: %+v", *options)
	}
}

func TestNewApigeeClientOptions(t *testing.T) {
	orig := *options
	defer func() { *options = orig }()

	NewApigeeClient(ApigeeClientOptions{Org: "neworg", Env: "newenv", Token: "newtok", ServiceAccount: "sa", NoOutput: true, NoWarnings: true})
	if options.Org != "neworg" || options.Env != "newenv" || options.Token != "newtok" || options.ServiceAccount != "sa" {
		t.Errorf("unexpected options: %+v", *options)
	}
	if options.ProjectID != "neworg" {
		t.Errorf("project id should default to org, got %q", options.ProjectID)
	}
	NewApigeeClient(ApigeeClientOptions{ProjectID: "pid", NoOutput: true, NoWarnings: true})
	if options.ProjectID != "pid" {
		t.Errorf("project id = %q", options.ProjectID)
	}
}

// ---- utils.go / lrowait.go ----

func TestIsNil(t *testing.T) {
	var nilPtr *int
	var nilMap map[string]int
	var nilSlice []int
	var nilChan chan int
	x := 1
	if !IsNil(nil) || !IsNil(nilPtr) || !IsNil(nilMap) || !IsNil(nilSlice) || !IsNil(nilChan) {
		t.Error("expected nil values to be nil")
	}
	if IsNil(&x) || IsNil(map[string]int{}) || IsNil([]int{1}) || IsNil(5) || IsNil("s") {
		t.Error("expected non-nil values to be non-nil")
	}
}

func TestEvery(t *testing.T) {
	calls := make(chan time.Time, 10)
	stop := Every(5*time.Millisecond, func(tm time.Time) bool {
		select {
		case calls <- tm:
		default:
		}
		return true
	})
	select {
	case <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for work function")
	}
	// signal the goroutine to exit
	stop <- true
	time.Sleep(50 * time.Millisecond)
	for len(calls) > 0 {
		<-calls
	}
	time.Sleep(50 * time.Millisecond)
	if len(calls) != 0 {
		t.Error("work function still running after stop")
	}

	// work function returning false stops the ticker loop
	done := make(chan struct{}, 10)
	_ = Every(5*time.Millisecond, func(time.Time) bool {
		done <- struct{}{}
		return false
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for work function")
	}
}

// ---- token.go / clifile.go (no network, no writes to the real home dir) ----

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// redirectTransport sends every request to srv, whatever the original host.
func redirectTransport(srv *httptest.Server) http.RoundTripper {
	u, _ := url.Parse(srv.URL)
	real := srv.Client().Transport
	return roundTripFunc(func(r *http.Request) (*http.Response, error) {
		r2 := r.Clone(r.Context())
		r2.URL.Scheme = u.Scheme
		r2.URL.Host = u.Host
		return real.RoundTrip(r2)
	})
}

func genPKCS8PEM(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func saveTokenState(t *testing.T) {
	t.Helper()
	unitSetup()
	origOpts := *options
	origAcct := account
	origPref := cliPref
	origClient := ApigeeAPIClient
	origTransport := http.DefaultTransport
	cliPref = &apigeeCLI{}
	t.Cleanup(func() {
		*options = origOpts
		account = origAcct
		cliPref = origPref
		ApigeeAPIClient = origClient
		http.DefaultTransport = origTransport
	})
}

func TestGetPrivateKeyAndGenerateJWT(t *testing.T) {
	saveTokenState(t)
	pemKey := genPKCS8PEM(t)

	k, err := getPrivateKey(pemKey)
	if err != nil || k == nil {
		t.Fatalf("getPrivateKey: %v", err)
	}

	account.ClientEmail = "sa@example.iam.gserviceaccount.com"
	jwtStr, err := generateJWT(pemKey)
	if err != nil {
		t.Fatalf("generateJWT: %v", err)
	}
	if parts := strings.Split(jwtStr, "."); len(parts) != 3 {
		t.Errorf("expected 3 jwt segments, got %d", len(parts))
	}

	// valid PEM block holding non-PKCS8 bytes
	bad := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("junk")}))
	if _, err := getPrivateKey(bad); err == nil {
		t.Error("expected parse error")
	}
	if _, err := generateJWT(bad); err == nil {
		t.Error("expected generateJWT error")
	}
}

func TestServiceAccountHelpers(t *testing.T) {
	saveTokenState(t)
	dir := t.TempDir()

	if err := readServiceAccount(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("expected error for missing file")
	}
	badJSON := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(badJSON, []byte("{bad"), 0o644)
	if err := readServiceAccount(badJSON); err == nil {
		t.Error("expected error for invalid json")
	}
	good := filepath.Join(dir, "sa.json")
	_ = os.WriteFile(good, []byte(`{"client_email":"a@b.c","private_key":"pk","project_id":"p"}`), 0o644)
	if err := readServiceAccount(good); err != nil {
		t.Fatal(err)
	}
	if getServiceAccountProperty("ClientEmail") != "a@b.c" || getServiceAccountProperty("PrivateKey") != "pk" ||
		getServiceAccountProperty("ProjectID") != "p" {
		t.Errorf("unexpected account: %+v", account)
	}
}

func TestGenerateAccessToken(t *testing.T) {
	saveTokenState(t)
	options.SkipCache = true
	account.ClientEmail = "sa@example.iam.gserviceaccount.com"
	pemKey := genPKCS8PEM(t)

	status := http.StatusOK
	body := `{"access_token":"generated-token","expires_in":3600,"token_type":"Bearer"}`
	var gotGrant string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotGrant = r.Form.Get("grant_type")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	http.DefaultTransport = redirectTransport(srv)

	tok, err := generateAccessToken(pemKey)
	if err != nil || tok != "generated-token" {
		t.Fatalf("got %q, %v", tok, err)
	}
	if GetApigeeToken() != "generated-token" {
		t.Error("token not stored in options")
	}
	if gotGrant != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
		t.Errorf("grant_type = %q", gotGrant)
	}

	status = http.StatusUnauthorized
	if _, err := generateAccessToken(pemKey); err == nil {
		t.Error("expected error on 401")
	}
	status = http.StatusOK
	body = "{bad"
	if _, err := generateAccessToken(pemKey); err == nil {
		t.Error("expected error on invalid json")
	}
}

func TestCheckAccessToken(t *testing.T) {
	saveTokenState(t)

	options.TokenCheck = true
	if !checkAccessToken() {
		t.Error("expected true when token check is skipped")
	}

	options.TokenCheck = false
	options.Token = "tok"
	status := http.StatusOK
	var gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.URL.Query().Get("access_token")
		w.WriteHeader(status)
	}))
	defer srv.Close()
	http.DefaultTransport = redirectTransport(srv)

	if !checkAccessToken() || gotToken != "tok" {
		t.Errorf("expected valid token, got token=%q", gotToken)
	}
	status = http.StatusBadRequest
	if checkAccessToken() {
		t.Error("expected invalid token")
	}
	srv.Close()
	if checkAccessToken() {
		t.Error("expected false when endpoint unreachable")
	}
}

func TestSetAccessToken(t *testing.T) {
	saveTokenState(t)
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	options.SkipCache = true
	options.TokenCheck = true // skip network validation
	dir := t.TempDir()

	t.Run("nothing provided", func(t *testing.T) {
		options.Token, options.ServiceAccount = "", ""
		cliPref.Token = ""
		if err := SetAccessToken(); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("cached token", func(t *testing.T) {
		options.Token, options.ServiceAccount = "", ""
		cliPref.Token = "cached"
		if err := SetAccessToken(); err != nil {
			t.Fatal(err)
		}
		if GetApigeeToken() != "cached" {
			t.Errorf("token = %q", GetApigeeToken())
		}
	})
	t.Run("token passed", func(t *testing.T) {
		options.Token = "passed"
		if err := SetAccessToken(); err != nil {
			t.Error(err)
		}
	})
	t.Run("expired token", func(t *testing.T) {
		options.Token = "passed"
		options.TokenCheck = false
		defer func() { options.TokenCheck = true }()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		}))
		defer srv.Close()
		http.DefaultTransport = redirectTransport(srv)
		if err := SetAccessToken(); err == nil {
			t.Error("expected expired error")
		}
	})
	t.Run("expired cached token", func(t *testing.T) {
		options.Token, options.ServiceAccount = "", ""
		cliPref.Token = "cached"
		options.TokenCheck = false
		defer func() { options.TokenCheck = true }()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		}))
		defer srv.Close()
		http.DefaultTransport = redirectTransport(srv)
		if err := SetAccessToken(); err == nil {
			t.Error("expected expired error")
		}
	})
	t.Run("service account errors", func(t *testing.T) {
		options.Token = ""
		options.ServiceAccount = filepath.Join(dir, "missing.json")
		if err := SetAccessToken(); err == nil {
			t.Error("expected read error")
		}

		noKey := filepath.Join(dir, "nokey.json")
		_ = os.WriteFile(noKey, []byte(`{"client_email":"a@b.c"}`), 0o644)
		options.ServiceAccount = noKey
		account = serviceAccount{}
		if err := SetAccessToken(); err == nil || !strings.Contains(err.Error(), "private key") {
			t.Errorf("expected private key error, got %v", err)
		}

		noEmail := filepath.Join(dir, "noemail.json")
		_ = os.WriteFile(noEmail, []byte(`{"private_key":"pk"}`), 0o644)
		options.ServiceAccount = noEmail
		account = serviceAccount{}
		if err := SetAccessToken(); err == nil || !strings.Contains(err.Error(), "client email") {
			t.Errorf("expected client email error, got %v", err)
		}
	})
	t.Run("service account success", func(t *testing.T) {
		options.Token = ""
		account = serviceAccount{}
		pemKey := genPKCS8PEM(t)
		saJSON, _ := json.Marshal(map[string]string{"client_email": "a@b.c", "private_key": pemKey})
		sa := filepath.Join(dir, "sa.json")
		_ = os.WriteFile(sa, saJSON, 0o644)
		options.ServiceAccount = sa
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"access_token":"from-sa"}`))
		}))
		defer srv.Close()
		http.DefaultTransport = redirectTransport(srv)
		if err := SetAccessToken(); err != nil {
			t.Fatal(err)
		}
		if GetApigeeToken() != "from-sa" {
			t.Errorf("token = %q", GetApigeeToken())
		}
	})
}

func TestGetMetadata(t *testing.T) {
	saveTokenState(t)
	var gotFlavor, gotPath string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotFlavor = r.Header.Get("Metadata-Flavor")
		gotPath = r.URL.Path
		w.WriteHeader(status)
		switch {
		case strings.HasSuffix(r.URL.Path, "/token"):
			_, _ = w.Write([]byte(`{"access_token":"meta-token"}`))
		default:
			_, _ = w.Write([]byte("value"))
		}
	}))
	defer srv.Close()
	ApigeeAPIClient = &RateLimitedHTTPClient{
		client:      &http.Client{Transport: redirectTransport(srv)},
		Ratelimiter: noAPIRateLimit,
	}

	b, err := getMetadata("email")
	if err != nil || string(b) != "value" {
		t.Fatalf("got %q, %v", b, err)
	}
	if gotFlavor != "Google" || !strings.HasSuffix(gotPath, "/service-accounts/default/email") {
		t.Errorf("flavor=%q path=%q", gotFlavor, gotPath)
	}

	if err := GetMetadataAccessToken(); err != nil {
		t.Fatal(err)
	}
	if GetApigeeToken() != "meta-token" {
		t.Errorf("token = %q", GetApigeeToken())
	}

	status = http.StatusForbidden
	if _, err := getMetadata("token"); err == nil {
		t.Error("expected error")
	}
	if err := GetMetadataAccessToken(); err == nil {
		t.Error("expected error from GetMetadataAccessToken")
	}

	t.Run("dry run", func(t *testing.T) {
		t.Setenv("APIGEECLI_DRYRUN", "1")
		b, err := getMetadata("email")
		if b != nil || err != nil {
			t.Errorf("got %q, %v", b, err)
		}
	})
}

func TestMetadataAccessTokenInvalidJSON(t *testing.T) {
	saveTokenState(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{bad"))
	}))
	defer srv.Close()
	ApigeeAPIClient = &RateLimitedHTTPClient{
		client:      &http.Client{Transport: redirectTransport(srv)},
		Ratelimiter: noAPIRateLimit,
	}
	if err := GetMetadataAccessToken(); err == nil {
		t.Error("expected json error")
	}
}

func TestPreferenceGetters(t *testing.T) {
	saveTokenState(t)
	cliPref = &apigeeCLI{Token: "t", LastCheck: "01-02-2006", Org: "o", GithubURL: "https://gh", Nocheck: true}

	if GetToken() != "t" || GetLastCheck() != "01-02-2006" || GetDefaultOrg() != "o" ||
		GetGithubURL() != "https://gh" || !GetNoCheck() {
		t.Errorf("unexpected preferences: %+v", *cliPref)
	}

	// empty values are no-ops and do not touch the file system
	if err := SetProxy(""); err != nil {
		t.Error(err)
	}
	if err := SetGithubURL(""); err != nil {
		t.Error(err)
	}
	if err := GetPreferences(); err != nil {
		t.Error(err)
	}

	// skip-cache token write is a no-op
	options.SkipCache = true
	if err := WriteToken("new"); err != nil {
		t.Error(err)
	}

	// checking twice on the same day does not write the file
	cliPref.LastCheck = time.Now().Format("01-02-2006")
	updated, err := TestAndUpdateLastCheck()
	if err != nil || !updated {
		t.Errorf("updated=%v err=%v", updated, err)
	}
}
