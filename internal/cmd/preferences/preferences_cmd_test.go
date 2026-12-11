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

package preferences

import (
	"encoding/json"
	"internal/apiclient"
	"internal/clilog"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// The preferences commands read and write ~/.apigeecli/config.json. Tests
// redirect that location to a temporary directory so they never touch the real
// file, which other test packages running in parallel also read. The returned
// path is where the preferences file will be created.
func isolatePrefs(t *testing.T) (file string) {
	t.Helper()
	home := t.TempDir()
	apiclient.SetPreferencesHomeDir(home)
	t.Cleanup(func() { apiclient.SetPreferencesHomeDir("") })
	return filepath.Join(home, ".apigeecli", "config.json")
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

// runCmd executes a subcommand of the preferences command and returns what
// was written to stdout. NewApigeeClient loads the preferences file, as the
// real CLI does before running any command.
func runCmd(t *testing.T, args ...string) (stdout string, err error) {
	t.Helper()

	origStdout := os.Stdout
	r, w, perr := os.Pipe()
	if perr != nil {
		t.Fatal(perr)
	}
	os.Stdout = w
	clilog.Init(false, false, false, true)
	apiclient.NewApigeeClient(apiclient.ApigeeClientOptions{
		TokenCheck:  true,
		PrintOutput: true,
	})

	for _, c := range Cmd.Commands() {
		resetFlags(c)
	}
	resetFlags(Cmd)
	org, region, proxyURL, gitHubURL = "", "", "", ""
	usestage, nocheck = false, false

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

func readPrefs(t *testing.T, file string) map[string]interface{} {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("preferences file not written: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("preferences file is not JSON: %v: %s", err, data)
	}
	return m
}

func TestCmdPreferencesSet(t *testing.T) {
	file := isolatePrefs(t)
	_, err := runCmd(t, "set",
		"--org", "my-org",
		"--region", "us-east1",
		"--proxy", "http://proxy.example.com:3128",
		"--github", "https://github.example.com",
		"--nocheck",
	)
	if err != nil {
		t.Fatalf("set failed: %v", err)
	}

	got := readPrefs(t, file)
	want := map[string]interface{}{
		"defaultOrg": "my-org",
		"region":     "us-east1",
		"proxyUrl":   "http://proxy.example.com:3128",
		"githubURL":  "https://github.example.com",
		"nocheck":    true,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("prefs[%s] = %v, want %v", k, got[k], v)
		}
	}
}

func TestCmdPreferencesSetOrgOnly(t *testing.T) {
	file := isolatePrefs(t)
	if _, err := runCmd(t, "set", "-o", "only-org"); err != nil {
		t.Fatalf("set failed: %v", err)
	}
	got := readPrefs(t, file)
	if got["defaultOrg"] != "only-org" {
		t.Errorf("defaultOrg = %v, want only-org", got["defaultOrg"])
	}
	for _, k := range []string{"region", "proxyUrl", "githubURL", "nocheck"} {
		if _, ok := got[k]; ok {
			t.Errorf("prefs[%s] should not be set, got %v", k, got[k])
		}
	}
}

func TestCmdPreferencesSetUpdatesExisting(t *testing.T) {
	file := isolatePrefs(t)
	if _, err := runCmd(t, "set", "--org", "first-org", "--region", "us-east1"); err != nil {
		t.Fatalf("first set failed: %v", err)
	}
	if _, err := runCmd(t, "set", "--org", "second-org"); err != nil {
		t.Fatalf("second set failed: %v", err)
	}
	got := readPrefs(t, file)
	if got["defaultOrg"] != "second-org" {
		t.Errorf("defaultOrg = %v, want second-org", got["defaultOrg"])
	}
	if got["region"] != "us-east1" {
		t.Errorf("region = %v, want existing value kept", got["region"])
	}
}

func TestCmdPreferencesGet(t *testing.T) {
	isolatePrefs(t)
	if _, err := runCmd(t, "set", "--org", "get-org", "--region", "europe-west1"); err != nil {
		t.Fatalf("set failed: %v", err)
	}
	out, err := runCmd(t, "get")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if !strings.Contains(out, `"defaultOrg": "get-org"`) {
		t.Errorf("stdout missing defaultOrg: %q", out)
	}
	if !strings.Contains(out, `"region": "europe-west1"`) {
		t.Errorf("stdout missing region: %q", out)
	}
}

func TestCmdPreferencesGetEmpty(t *testing.T) {
	isolatePrefs(t)
	out, err := runCmd(t, "get")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if strings.TrimSpace(out) != "{}" {
		t.Errorf("stdout = %q, want {}", out)
	}
}

func TestCmdPreferencesAlias(t *testing.T) {
	isolatePrefs(t)
	if Cmd.Name() != "preferences" || len(Cmd.Aliases) != 1 || Cmd.Aliases[0] != "prefs" {
		t.Errorf("unexpected command name/aliases: %s %v", Cmd.Name(), Cmd.Aliases)
	}
	for _, name := range []string{"set", "get", "remove"} {
		if c, _, err := Cmd.Find([]string{name}); err != nil || c.Name() != name {
			t.Errorf("subcommand %s not registered: %v", name, err)
		}
	}
}

func TestCmdPreferencesRemove(t *testing.T) {
	file := isolatePrefs(t)
	if _, err := runCmd(t, "set", "--org", "rm-org"); err != nil {
		t.Fatalf("set failed: %v", err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("preferences file should exist: %v", err)
	}
	if _, err := runCmd(t, "remove"); err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("preferences file should be removed, stat err = %v", err)
	}
}

func TestCmdPreferencesRemoveMissingFile(t *testing.T) {
	isolatePrefs(t)
	if _, err := runCmd(t, "remove"); err == nil {
		t.Fatal("expected error when preferences file does not exist")
	}
}
