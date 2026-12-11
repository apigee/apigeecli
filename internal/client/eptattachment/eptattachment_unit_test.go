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

package eptattachment

import (
	"internal/client/clienttest"
	"net/http"
	"strings"
	"testing"
)

const eptPath = "/v1/organizations/test-org/endpointAttachments"

func TestUnitCreate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(eptPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.URL.Query().Get("endpointAttachmentId"); got != "ept1" {
			t.Errorf("endpointAttachmentId = %q, want ept1", got)
		}
		_, _ = w.Write([]byte(`{"name":"operations/1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("ept1", "projects/p/regions/r/serviceAttachments/sa", "us-west1")
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "operations/1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(eptPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"bad"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("ept1", "sa", "us-west1"); err == nil {
		t.Fatal("expected error on 400, got nil")
	}
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(eptPath+"/ept1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"ept1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("ept1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "ept1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(eptPath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

// Delete currently passes "DELETE" as the request payload rather than the
// HTTP method, so the request is sent as a POST. This test only verifies the
// target path.
func TestUnitDelete(t *testing.T) {
	called := false
	mux := http.NewServeMux()
	mux.HandleFunc(eptPath+"/ept1", func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"operations/2"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("ept1"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(eptPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"endpointAttachments":[{"name":"ept1"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "ept1") {
		t.Errorf("unexpected response: %s", resp)
	}
}
