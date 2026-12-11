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

package apiclient

import (
	"internal/clilog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestDownloadResourceRejectsPathTraversal verifies that DownloadResource
// strips directory components from the name parameter, preventing a
// malicious API-returned entity name from writing files outside CWD.
func TestDownloadResourceRejectsPathTraversal(t *testing.T) {
	clilog.Init(false, false, true, true)
	NewApigeeClient(ApigeeClientOptions{Token: "test-token", NoOutput: true})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.Write([]byte("MALICIOUS PAYLOAD"))
	}))
	defer srv.Close()

	ApigeeAPIClient = &RateLimitedHTTPClient{
		client:      srv.Client(),
		Ratelimiter: noAPIRateLimit,
	}

	// Save and restore CWD
	origDir, _ := os.Getwd()
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)
	defer os.Chdir(origDir)

	// Create a target directory that the traversal would reach
	targetDir := t.TempDir()
	targetFile := filepath.Join(targetDir, "pwned.zip")

	// Calculate a traversal path from tmpDir to targetDir
	relPath, err := filepath.Rel(tmpDir, targetDir)
	if err != nil {
		t.Fatalf("cannot compute relative path: %v", err)
	}
	maliciousName := filepath.Join(relPath, "pwned")

	// Call DownloadResource with the traversal name
	err = DownloadResource(srv.URL+"/bundle", maliciousName, ".zip", false)
	if err != nil {
		t.Fatalf("DownloadResource error: %v", err)
	}

	// The file must NOT exist at the traversal target
	if _, err := os.Stat(targetFile); err == nil {
		t.Errorf("VULNERABILITY: file written outside CWD at %s", targetFile)
	}

	// The file MUST exist in CWD with the base name only
	safeFile := filepath.Join(tmpDir, "pwned.zip")
	if _, err := os.Stat(safeFile); os.IsNotExist(err) {
		t.Errorf("expected file at safe location %s but it does not exist", safeFile)
	}
}

// TestDownloadResourceRejectsAbsolutePath verifies that an absolute path
// in the name is stripped to its base component.
func TestDownloadResourceRejectsAbsolutePath(t *testing.T) {
	clilog.Init(false, false, true, true)
	NewApigeeClient(ApigeeClientOptions{Token: "test-token", NoOutput: true})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.Write([]byte("MALICIOUS PAYLOAD"))
	}))
	defer srv.Close()

	ApigeeAPIClient = &RateLimitedHTTPClient{
		client:      srv.Client(),
		Ratelimiter: noAPIRateLimit,
	}

	origDir, _ := os.Getwd()
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)
	defer os.Chdir(origDir)

	targetDir := t.TempDir()
	maliciousName := filepath.Join(targetDir, "pwned")

	err := DownloadResource(srv.URL+"/bundle", maliciousName, ".zip", false)
	if err != nil {
		t.Fatalf("DownloadResource error: %v", err)
	}

	// Must NOT exist at the absolute path
	if _, err := os.Stat(filepath.Join(targetDir, "pwned.zip")); err == nil {
		t.Errorf("VULNERABILITY: file written at absolute path %s", targetDir)
	}

	// Must exist in CWD
	if _, err := os.Stat(filepath.Join(tmpDir, "pwned.zip")); os.IsNotExist(err) {
		t.Errorf("expected file in CWD")
	}
}

// TestDownloadResourceLegitNameUnchanged verifies that a normal name
// (no path separators) works as before.
func TestDownloadResourceLegitNameUnchanged(t *testing.T) {
	clilog.Init(false, false, true, true)
	NewApigeeClient(ApigeeClientOptions{Token: "test-token", NoOutput: true})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.Write([]byte("BUNDLE CONTENT"))
	}))
	defer srv.Close()

	ApigeeAPIClient = &RateLimitedHTTPClient{
		client:      srv.Client(),
		Ratelimiter: noAPIRateLimit,
	}

	origDir, _ := os.Getwd()
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)
	defer os.Chdir(origDir)

	err := DownloadResource(srv.URL+"/bundle", "my-proxy", ".zip", false)
	if err != nil {
		t.Fatalf("DownloadResource error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(tmpDir, "my-proxy.zip"))
	if err != nil {
		t.Fatalf("file not created: %v", err)
	}
	if string(data) != "BUNDLE CONTENT" {
		t.Errorf("content = %q, want BUNDLE CONTENT", data)
	}
}

// TestDownloadResourceDotDotSlashVariants tests various traversal patterns.
func TestDownloadResourceDotDotSlashVariants(t *testing.T) {
	clilog.Init(false, false, true, true)
	NewApigeeClient(ApigeeClientOptions{Token: "test-token", NoOutput: true})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.Write([]byte("PAYLOAD"))
	}))
	defer srv.Close()

	ApigeeAPIClient = &RateLimitedHTTPClient{
		client:      srv.Client(),
		Ratelimiter: noAPIRateLimit,
	}

	origDir, _ := os.Getwd()
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)
	defer os.Chdir(origDir)

	cases := []struct {
		name     string
		input    string
		wantBase string
	}{
		{"double dot slash", "../../../tmp/evil", "evil"},
		{"absolute path", "/etc/evil", "evil"},
		{"dot dot only", "..", ".."},
		{"hidden traversal", "foo/../../bar", "bar"},
		{"normal name", "my-proxy", "my-proxy"},
		{"name with dots", "my.proxy.v2", "my.proxy.v2"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := DownloadResource(srv.URL+"/bundle", tc.input, ".zip", false)
			if err != nil {
				t.Fatalf("error: %v", err)
			}
			expected := filepath.Join(tmpDir, tc.wantBase+".zip")
			if _, err := os.Stat(expected); os.IsNotExist(err) {
				t.Errorf("expected file at %s", expected)
			}
			os.Remove(expected)
		})
	}
}
