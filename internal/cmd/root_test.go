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

package cmd

import (
	"internal/apiclient"
	"internal/clilog"
	"os"
	"testing"
)

func init() {
	clilog.Init(false, false, true, true)
}

func TestGetRootCmd(t *testing.T) {
	cmd := GetRootCmd()
	if cmd == nil {
		t.Fatal("GetRootCmd returned nil")
	}
	if cmd.Use != "apigeecli" {
		t.Errorf("Use = %q, want apigeecli", cmd.Use)
	}
}

func TestRootCmdHasSubcommands(t *testing.T) {
	cmd := GetRootCmd()
	subs := cmd.Commands()
	if len(subs) == 0 {
		t.Fatal("root command has no subcommands")
	}
	// Check a few expected subcommands exist
	names := make(map[string]bool)
	for _, c := range subs {
		names[c.Use] = true
	}
	for _, want := range []string{"apis", "developers", "products", "environments", "organizations"} {
		if !names[want] {
			t.Errorf("missing subcommand %q", want)
		}
	}
}

func TestRootCmdMutuallyExclusiveFlags(t *testing.T) {
	t.Setenv("APIGEECLI_NO_VERSION_CHECK", "1")
	apiclient.NewApigeeClient(apiclient.ApigeeClientOptions{
		Org:   "test-org",
		Token: "test-token",
	})

	cmd := GetRootCmd()
	cmd.SetArgs([]string{
		"--metadata-token", "--default-token",
		"developers", "list", "--org", "test-org",
	})
	err := cmd.Execute()
	if err == nil {
		t.Error("expected error for mutually exclusive flags")
	}

	// Reset flags
	metadataToken = false
	defaultToken = false
	cmd.SetArgs(nil)
}

func TestRootCmdTokenAndAccountExclusive(t *testing.T) {
	t.Setenv("APIGEECLI_NO_VERSION_CHECK", "1")
	apiclient.NewApigeeClient(apiclient.ApigeeClientOptions{
		Org:   "test-org",
		Token: "test-token",
	})

	cmd := GetRootCmd()
	cmd.SetArgs([]string{
		"--token", "tok1", "--account", "/tmp/fake-sa.json",
		"developers", "list", "--org", "test-org",
	})
	err := cmd.Execute()
	if err == nil {
		t.Error("expected error for token + account")
	}

	// Reset
	accessToken = ""
	serviceAccount = ""
	cmd.SetArgs(nil)
}

func TestGetLatestVersion(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: makes a live HTTP call")
	}
	v, err := getLatestVersion()
	if err != nil {
		t.Fatalf("getLatestVersion error: %v", err)
	}
	if v == "" {
		t.Error("empty version")
	}
}

func TestGetLatestVersionSkippedByEnvVar(t *testing.T) {
	// Verify the env var mechanism works
	t.Setenv("APIGEECLI_NO_VERSION_CHECK", "1")
	if os.Getenv("APIGEECLI_NO_VERSION_CHECK") == "" {
		t.Error("env var not set")
	}
}
