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

package sites

import (
	"internal/client/clienttest"
	"net/http"
	"strings"
	"testing"
)

const sitesPath = "/v1/organizations/test-org/sites"

// sites.go has no Get function; List and GetSiteIDs are the read paths.
func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(sitesPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"site1"},{"id":"site2"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "site1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(sitesPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitGetSiteIDs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(sitesPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"site1"},{"id":"site2"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	ids, err := GetSiteIDs()
	if err != nil {
		t.Fatalf("GetSiteIDs returned error: %v", err)
	}
	if len(ids) != 2 || ids[0] != "site1" || ids[1] != "site2" {
		t.Errorf("ids = %v", ids)
	}
}

func TestUnitGetSiteIDsError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(sitesPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetSiteIDs(); err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}
