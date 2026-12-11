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

package operations

import (
	"encoding/json"
	"internal/client/clienttest"
	"net/http"
	"strings"
	"testing"
)

const opsPath = "/v1/organizations/test-org/operations"

const opsListBody = `{"operations":[
  {"name":"op1","metadata":{"state":"FINISHED"},"done":true},
  {"name":"op2","metadata":{"state":"FINISHED"},"done":true,"error":{"code":3,"message":"bad"}},
  {"name":"op3","metadata":{"state":"IN_PROGRESS"}}
]}`

func opNames(t *testing.T, body []byte) []string {
	t.Helper()
	var out ops
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	names := []string{}
	for _, o := range out.Operations {
		names = append(names, o.Name)
	}
	return names
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(opsPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != opsPath+"/op1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"op1","done":true}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("op1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), `"op1"`) {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(opsPath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitListNoFilter(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(opsPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(opsListBody))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List("", Both)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if got := opNames(t, resp); len(got) != 3 {
		t.Errorf("names = %v, want 3 operations", got)
	}
}

func TestUnitListFilterState(t *testing.T) {
	tests := []struct {
		name  string
		state OperationCompleteState
		want  []string
	}{
		{"both", Both, []string{"op1", "op2"}},
		{"success", Success, []string{"op1"}},
		{"failed", Failed, []string{"op2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc(opsPath, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(opsListBody))
			})
			clienttest.SetupMockClient(t, mux)

			resp, err := List("FINISHED", tt.state)
			if err != nil {
				t.Fatalf("List returned error: %v", err)
			}
			got := opNames(t, resp)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("names = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUnitListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(opsPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List("FINISHED", Both); err == nil {
		t.Fatal("expected error on 403, got nil")
	}
	if _, err := List("", Both); err == nil {
		t.Fatal("expected error on 403 without filter, got nil")
	}
}

func TestUnitFilterOperationBadJSON(t *testing.T) {
	if _, err := filterOperation([]byte(`not json`), "FINISHED", Both); err == nil {
		t.Fatal("expected unmarshal error")
	}
}

func TestUnitFilterOperationNoMatch(t *testing.T) {
	resp, err := filterOperation([]byte(opsListBody), "UNKNOWN", Both)
	if err != nil {
		t.Fatalf("filterOperation returned error: %v", err)
	}
	if got := opNames(t, resp); len(got) != 0 {
		t.Errorf("names = %v, want none", got)
	}
}

func TestUnitListFilterBadJSON(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(opsPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List("FINISHED", Both); err == nil {
		t.Fatal("expected unmarshal error")
	}
}
