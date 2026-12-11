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

package cache

import (
	"internal/client/clienttest"
	"net/http"
	"strings"
	"testing"
)

const cachesPath = "/v1/organizations/test-org/environments/test-env/caches"

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(cachesPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`["cache1","cache2"]`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "cache1") || !strings.Contains(string(resp), "cache2") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(cachesPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(); err == nil {
		t.Fatal("expected error on 403, got nil")
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(cachesPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != cachesPath+"/my-cache" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"my-cache"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Delete("my-cache")
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	if !strings.Contains(string(resp), "my-cache") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDeleteNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(cachesPath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}
