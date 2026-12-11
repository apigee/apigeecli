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

package apis

import (
	"sort"
	"strings"
	"testing"
)

func TestIsRevisionDeployed(t *testing.T) {
	tests := []struct {
		name      string
		revisions map[string]bool
		revision  string
		want      bool
	}{
		{"present", map[string]bool{"1": true, "2": true}, "2", true},
		{"absent", map[string]bool{"1": true, "2": true}, "3", false},
		{"nil map", nil, "1", false},
		{"empty map", map[string]bool{}, "1", false},
		{"empty revision absent", map[string]bool{"1": true}, "", false},
		{"key present with false value", map[string]bool{"1": false}, "1", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isRevisionDeployed(tt.revisions, tt.revision); got != tt.want {
				t.Errorf("isRevisionDeployed() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetRevisions(t *testing.T) {
	tests := []struct {
		name string
		in   map[string]bool
		want []string
	}{
		{"nil", nil, nil},
		{"empty", map[string]bool{}, nil},
		{"single", map[string]bool{"5": true}, []string{"5"}},
		{"multiple", map[string]bool{"1": true, "10": true, "2": true}, []string{"1", "10", "2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := getRevisions(tt.in)
			var parts []string
			if got != "" {
				parts = strings.Split(got, ",")
			}
			// map iteration order is random, so compare sorted
			sort.Strings(parts)
			want := append([]string(nil), tt.want...)
			sort.Strings(want)
			if len(parts) != len(want) {
				t.Fatalf("getRevisions() = %q, want elements %v", got, want)
			}
			for i := range parts {
				if parts[i] != want[i] {
					t.Errorf("getRevisions() = %q, want elements %v", got, want)
					break
				}
			}
		})
	}
}

func TestKeepRevision(t *testing.T) {
	tests := []struct {
		name     string
		revision string
		keepList []string
		want     bool
	}{
		{"nil keep list", "1", nil, true},
		{"empty keep list", "1", []string{}, true},
		{"revision in keep list", "2", []string{"1", "2", "3"}, false},
		{"revision not in keep list", "4", []string{"1", "2", "3"}, true},
		{"single element match", "1", []string{"1"}, false},
		{"single element no match", "2", []string{"1"}, true},
		{"prefix is not a match", "1", []string{"10"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keepRevision(tt.revision, tt.keepList); got != tt.want {
				t.Errorf("keepRevision(%q, %v) = %v, want %v", tt.revision, tt.keepList, got, tt.want)
			}
		})
	}
}

func TestMaxRevision(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want string
	}{
		{"nil defaults to 1", nil, "1"},
		{"empty defaults to 1", []string{}, "1"},
		{"single element", []string{"7"}, "7"},
		{"single element 1", []string{"1"}, "1"},
		{"ascending", []string{"1", "2", "3"}, "3"},
		{"descending", []string{"9", "4", "2"}, "9"},
		{"numeric not lexical", []string{"9", "10", "2"}, "10"},
		{"unsorted", []string{"3", "12", "5", "8"}, "12"},
		{"non-numeric ignored", []string{"abc", "4"}, "4"},
		{"all non-numeric defaults to 1", []string{"abc", "x"}, "1"},
		{"duplicates", []string{"5", "5", "5"}, "5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := maxRevision(tt.in); got != tt.want {
				t.Errorf("maxRevision(%v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
