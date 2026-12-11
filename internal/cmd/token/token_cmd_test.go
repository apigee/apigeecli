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

package token

import (
	"internal/apiclient"
	"internal/clilog"
	"io"
	"os"
	"strings"
	"testing"
)

// runCmd executes the token command with the given args and returns what
// was written to stdout. The client is configured with SkipCache so that
// no token is ever written to the real preferences file, and token
// validation is skipped so no network call is made.
func runCmd(t *testing.T, token, serviceAccountPath string, args ...string) (stdout string, err error) {
	t.Helper()

	// The command never binds a service account flag, so the client falls
	// back to this environment variable. An empty value clears it.
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", serviceAccountPath)

	origStdout := os.Stdout
	r, w, perr := os.Pipe()
	if perr != nil {
		t.Fatal(perr)
	}
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = origStdout })

	apiclient.NewApigeeClient(apiclient.ApigeeClientOptions{
		Org:         "test-org",
		TokenCheck:  true,
		SkipCache:   true,
		PrintOutput: true,
	})
	// NewApigeeClient ignores an empty token, so set it explicitly.
	apiclient.SetApigeeToken(token)
	apiclient.SetServiceAccount("")
	t.Cleanup(func() {
		apiclient.SetApigeeToken("")
		apiclient.SetServiceAccount("")
		clilog.Init(false, false, true, true)
	})

	serviceAccount = ""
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
	return string(out), err
}

func TestCmdTokenSubcommands(t *testing.T) {
	want := map[string]bool{"gen": false, "cache": false}
	for _, c := range Cmd.Commands() {
		if _, ok := want[c.Name()]; ok {
			want[c.Name()] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("subcommand %q is not registered under token", name)
		}
	}
	if Cmd.Use != "token" {
		t.Errorf("Use = %q, want token", Cmd.Use)
	}
}

func TestCmdTokenGen(t *testing.T) {
	out, err := runCmd(t, "my-test-token", "", "gen")
	if err != nil {
		t.Fatalf("gen failed: %v", err)
	}
	if got := strings.TrimSpace(out); got != "my-test-token" {
		t.Errorf("stdout = %q, want the token", got)
	}
	if got := apiclient.GetApigeeToken(); got != "my-test-token" {
		t.Errorf("client token = %q, want my-test-token", got)
	}
}

func TestCmdTokenGenMissingServiceAccount(t *testing.T) {
	missing := t.TempDir() + "/does-not-exist.json"
	out, err := runCmd(t, "", missing, "gen")
	if err == nil {
		t.Fatal("expected an error for a missing service account file")
	}
	if !strings.Contains(err.Error(), "error reading config file") {
		t.Errorf("error = %v, want it to mention reading the config file", err)
	}
	if strings.TrimSpace(out) != "" {
		t.Errorf("stdout = %q, want no output on failure", out)
	}
}

func TestCmdTokenCache(t *testing.T) {
	out, err := runCmd(t, "cached-token", "", "cache")
	if err != nil {
		t.Fatalf("cache failed: %v", err)
	}
	if !strings.Contains(out, "Token cached-token cached") {
		t.Errorf("stdout = %q, want it to report the cached token", out)
	}
}

func TestCmdTokenCacheInvalidServiceAccountFile(t *testing.T) {
	bad := t.TempDir() + "/sa.json"
	if err := os.WriteFile(bad, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runCmd(t, "", bad, "cache")
	if err == nil {
		t.Fatal("expected an error for an invalid service account file")
	}
	if !strings.Contains(err.Error(), "error reading config file") {
		t.Errorf("error = %v, want it to mention reading the config file", err)
	}
}
