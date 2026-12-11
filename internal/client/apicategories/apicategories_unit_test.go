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

package apicategories

import (
	"internal/client/clienttest"
	"io"
	"net/http"
	"strings"
	"testing"
)

const catPath = "/v1/organizations/test-org/sites/site1/apicategories"

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"status":"success","data":[{"id":"c1","name":"cat1"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List("site1")
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "cat1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List("site1"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != catPath+"/c1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"success"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Delete("site1", "c1")
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	if !strings.Contains(string(resp), "success") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDeleteError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath+"/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("site1", "missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitCreate(t *testing.T) {
	var gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"status":"success","data":{"id":"c1","name":"cat1"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("site1", "cat1")
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "cat1") {
		t.Errorf("unexpected response: %s", resp)
	}
	if !strings.Contains(gotBody, `"siteId":"site1"`) || !strings.Contains(gotBody, `"name":"cat1"`) {
		t.Errorf("unexpected body: %s", gotBody)
	}
}

func TestUnitCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"exists"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("site1", "cat1"); err == nil {
		t.Fatal("expected error on 409, got nil")
	}
}

func TestUnitUpdate(t *testing.T) {
	var gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s, want PATCH", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"status":"success"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Update("site1", "renamed")
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if !strings.Contains(string(resp), "success") {
		t.Errorf("unexpected response: %s", resp)
	}
	if !strings.Contains(gotBody, `"name":"renamed"`) {
		t.Errorf("unexpected body: %s", gotBody)
	}
}

func TestUnitUpdateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"bad"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Update("site1", "x"); err == nil {
		t.Fatal("expected error on 400, got nil")
	}
}

const catListBody = `{"status":"success","data":[{"id":"c1","name":"cat1"},{"id":"c2","name":"cat2"}]}`

func TestUnitGetByName(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(catListBody))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetByName("site1", "cat2")
	if err != nil {
		t.Fatalf("GetByName returned error: %v", err)
	}
	if !strings.Contains(string(resp), `"id":"c2"`) {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetByNameNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(catListBody))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetByName("site1", "nope"); err == nil {
		t.Fatal("expected not-found error, got nil")
	}
}

func TestUnitGetByNameListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetByName("site1", "cat1"); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestUnitGetIDByName(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(catListBody))
	})
	clienttest.SetupMockClient(t, mux)

	id, err := GetIDByName("site1", "cat1")
	if err != nil {
		t.Fatalf("GetIDByName returned error: %v", err)
	}
	if id != "c1" {
		t.Errorf("id = %q, want c1", id)
	}
}

func TestUnitGetIDByNameNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(catPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(catListBody))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetIDByName("site1", "nope"); err == nil {
		t.Fatal("expected error, got nil")
	}
}
