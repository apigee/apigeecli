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
package spaces

import (
	"internal/client/clienttest"
	"io"
	"net/http"
	"strings"
	"testing"
)

const spPath = "/v1/organizations/test-org/spaces"

func TestUnitCreate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"name":"sp1"`) || !strings.Contains(string(b), `"displayName":"Space 1"`) {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"name":"sp1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("sp1", "Space 1")
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "sp1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"exists"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("sp1", "Space 1"); err == nil {
		t.Fatal("expected error on 409, got nil")
	}
}

func TestUnitUpdate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spPath+"/sp1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s, want PATCH", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"displayName":"New"`) {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"name":"sp1","displayName":"New"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Update("sp1", "New")
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if !strings.Contains(string(resp), "New") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spPath+"/sp1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"sp1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("sp1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "sp1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spPath+"/", func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc(spPath+"/sp1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("sp1"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"spaces":[{"name":"sp1"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "sp1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetIAM(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spPath+"/sp1:getIamPolicy", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"etag":"abc","bindings":[]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetIAM("sp1")
	if err != nil {
		t.Fatalf("GetIAM returned error: %v", err)
	}
	if !strings.Contains(string(resp), "etag") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitTestIAM(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(spPath+"/sp1:testIamPermissions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "apigee.apis.get") {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"permissions":["apigee.apis.get"]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := TestIAM("sp1", "apis", "get")
	if err != nil {
		t.Fatalf("TestIAM returned error: %v", err)
	}
	if !strings.Contains(string(resp), "apigee.apis.get") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitSetIAMInvalidMemberType(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())

	if err := SetIAM("sp1", "a@b.com", "viewer", "bogus"); err == nil {
		t.Fatal("expected error for invalid member type")
	}
}

func TestUnitRemoveIAMInvalidMemberType(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())

	if err := RemoveIAM("sp1", "bogus:a@b.com", "viewer"); err == nil {
		t.Fatal("expected error for invalid member type")
	}
}

func TestUnitIsValidMemberType(t *testing.T) {
	for _, mt := range []string{"serviceAccount", "group", "user", "domain"} {
		if !isValidMemberType(mt) {
			t.Errorf("%s should be valid", mt)
		}
	}
	if isValidMemberType("bogus") {
		t.Error("bogus should be invalid")
	}
}
