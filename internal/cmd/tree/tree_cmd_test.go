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

package tree

import (
	"internal/clilog"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// newRoot builds a small command tree with tree.Cmd attached, because the
// tree command prints from the root of whatever command contains it.
func newRoot() *cobra.Command {
	root := &cobra.Command{Use: "root", Short: "Root command"}
	alpha := &cobra.Command{Use: "alpha", Short: "Alpha command", Run: func(*cobra.Command, []string) {}}
	beta := &cobra.Command{Use: "beta", Short: "Beta command", Run: func(*cobra.Command, []string) {}}
	gamma := &cobra.Command{Use: "gamma", Short: "Gamma command", Run: func(*cobra.Command, []string) {}}
	alpha.AddCommand(beta, gamma)
	root.AddCommand(alpha)
	root.AddCommand(Cmd)
	return root
}

// runTree runs "tree" on a fresh root and returns stdout split into lines.
func runTree(t *testing.T, root *cobra.Command, args ...string) (lines []string, err error) {
	t.Helper()

	origStdout := os.Stdout
	r, w, perr := os.Pipe()
	if perr != nil {
		t.Fatal(perr)
	}
	os.Stdout = w
	t.Cleanup(func() {
		os.Stdout = origStdout
		root.RemoveCommand(Cmd)
		clilog.Init(false, false, true, true)
	})
	clilog.Init(false, true, false, true)

	root.SetArgs(args)
	root.SilenceUsage = true
	root.SilenceErrors = true
	var errBuf strings.Builder
	root.SetErr(&errBuf)
	root.SetOut(&errBuf)
	err = root.Execute()

	_ = w.Close()
	os.Stdout = origStdout
	out, _ := io.ReadAll(r)
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n"), err
}

func TestCmdTreeMetadata(t *testing.T) {
	if Cmd.Use != "tree" {
		t.Errorf("Use = %q, want tree", Cmd.Use)
	}
	if Cmd.Short == "" {
		t.Error("Short description is empty")
	}
}

func TestCmdTreePrintsHierarchy(t *testing.T) {
	root := newRoot()
	lines, err := runTree(t, root, "tree")
	if err != nil {
		t.Fatalf("tree failed: %v", err)
	}

	if lines[0] != "root - Root command" {
		t.Errorf("first line = %q, want the root command without a prefix", lines[0])
	}

	// Commands are sorted by name; alpha sorts first and tree is last.
	// Depth 1 uses a branch marker; depth 2 adds a vertical bar for the
	// parent that is not the last child.
	want := []string{
		"├── alpha - Alpha command",
		"│   ├── beta - Beta command",
		"│   └── gamma - Gamma command",
		"└── tree - Prints apigeecli command Tree",
	}
	pos := -1
	for _, w := range want {
		found := false
		for i, l := range lines {
			if l == w && i > pos {
				pos, found = i, true
				break
			}
		}
		if !found {
			t.Errorf("missing or out-of-order line %q in output:\n%s", w, strings.Join(lines, "\n"))
		}
	}
}

func TestCmdTreeIncludesEveryCommand(t *testing.T) {
	root := newRoot()
	lines, err := runTree(t, root, "tree")
	if err != nil {
		t.Fatalf("tree failed: %v", err)
	}
	// One line per command, counting the root, including the commands cobra
	// adds on execution (help, completion and its shells).
	var count func(*cobra.Command) int
	count = func(c *cobra.Command) int {
		n := 1
		for _, sc := range c.Commands() {
			n += count(sc)
		}
		return n
	}
	if got, want := len(lines), count(root); got != want {
		t.Errorf("printed %d lines, want %d (one per command)", got, want)
	}
}

func TestCmdTreeSilentForOtherCommands(t *testing.T) {
	root := newRoot()
	lines, err := runTree(t, root, "alpha")
	if err != nil {
		t.Fatalf("alpha failed: %v", err)
	}
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			t.Errorf("running another command printed %q, want no tree output", l)
		}
	}
}
