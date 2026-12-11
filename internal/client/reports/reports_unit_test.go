// Copyright 2024 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package reports

import (
	"internal/client/clienttest"
	"io"
	"net/http"
	"strings"
	"testing"
)

const repPath = "/v1/organizations/test-org/reports"

func TestUnitCreate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(repPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"name":"r1"`) {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"name":"r1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create([]byte(`{"name":"r1"}`))
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "r1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(repPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"bad"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create([]byte(`{}`)); err == nil {
		t.Fatal("expected error on 400, got nil")
	}
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(repPath+"/r1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"r1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("r1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "r1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(repPath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(repPath+"/r1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"r1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("r1"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
}

func TestUnitList(t *testing.T) {
	for _, expand := range []bool{true, false} {
		want := "false"
		if expand {
			want = "true"
		}
		mux := http.NewServeMux()
		mux.HandleFunc(repPath, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf("method = %s, want GET", r.Method)
			}
			if got := r.URL.Query().Get("expand"); got != want {
				t.Errorf("expand = %q, want %q", got, want)
			}
			_, _ = w.Write([]byte(`{"qualifier":[{"name":"r1"}]}`))
		})
		clienttest.SetupMockClient(t, mux)

		resp, err := List(expand)
		if err != nil {
			t.Fatalf("List(%v) returned error: %v", expand, err)
		}
		if !strings.Contains(string(resp), "r1") {
			t.Errorf("unexpected response: %s", resp)
		}
	}
}
