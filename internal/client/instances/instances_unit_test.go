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
package instances

import (
	"internal/client/clienttest"
	"io"
	"net/http"
	"strings"
	"testing"
)

const instBase = "/v1/organizations/test-org/instances"

func TestUnitCreate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		for _, want := range []string{`"name":"inst1"`, `"location":"us-west1"`, `"ipRange":"10.0.0.0/22"`, `"diskEncryptionKeyName":"key"`, `consumerAcceptList`} {
			if !strings.Contains(string(b), want) {
				t.Errorf("body %s missing %s", b, want)
			}
		}
		_, _ = w.Write([]byte(`{"name":"operations/1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("inst1", "us-west1", "key", "10.0.0.0/22", []string{"proj1"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "operations/1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateMinimal(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		for _, unwanted := range []string{"ipRange", "diskEncryptionKeyName", "consumerAcceptList"} {
			if strings.Contains(string(b), unwanted) {
				t.Errorf("body %s should not contain %s", b, unwanted)
			}
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("inst1", "us-west1", "", "", nil); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
}

func TestUnitCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"exists"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("inst1", "us-west1", "", "", nil); err == nil {
		t.Fatal("expected error on 409, got nil")
	}
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"inst1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("inst1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "inst1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/", func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc(instBase+"/inst1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"operations/2"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("inst1"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"instances":[{"name":"inst1"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "inst1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitUpdate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s, want PATCH", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "consumerAcceptList") {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"name":"operations/3"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Update("inst1", []string{"proj1"})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if !strings.Contains(string(resp), "operations/3") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitUpdateEmptyList(t *testing.T) {
	called := false
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		called = true
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Update("inst1", nil)
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if resp != nil || called {
		t.Errorf("expected no request and nil response, got called=%v resp=%s", called, resp)
	}
}

func TestUnitAttach(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/attachments", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"environment":"env1"`) {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"name":"operations/4"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Attach("inst1", "env1"); err != nil {
		t.Fatalf("Attach returned error: %v", err)
	}
}

func TestUnitListAttach(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/attachments", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"attachments":[{"name":"att1","environment":"test-env"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := ListAttach("inst1")
	if err != nil {
		t.Fatalf("ListAttach returned error: %v", err)
	}
	if !strings.Contains(string(resp), "att1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetAttach(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/attachments/att1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"att1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetAttach("att1", "inst1")
	if err != nil {
		t.Fatalf("GetAttach returned error: %v", err)
	}
	if !strings.Contains(string(resp), "att1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDetach(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/attachments/att1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"operations/5"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Detach("att1", "inst1"); err != nil {
		t.Fatalf("Detach returned error: %v", err)
	}
}

// attachMux serves a list of attachments for inst1 plus handlers for att1.
func attachMux(t *testing.T, wantMethod string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/attachments", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"attachments":[{"name":"att1","environment":"test-env"},{"name":"att2","environment":"other"}]}`))
	})
	mux.HandleFunc(instBase+"/inst1/attachments/att1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != wantMethod {
			t.Errorf("method = %s, want %s", r.Method, wantMethod)
		}
		_, _ = w.Write([]byte(`{"name":"att1"}`))
	})
	return mux
}

func TestUnitGetEnv(t *testing.T) {
	clienttest.SetupMockClient(t, attachMux(t, http.MethodGet))

	resp, err := GetEnv("inst1")
	if err != nil {
		t.Fatalf("GetEnv returned error: %v", err)
	}
	if !strings.Contains(string(resp), "att1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitDetachEnv(t *testing.T) {
	clienttest.SetupMockClient(t, attachMux(t, http.MethodDelete))

	if _, err := DetachEnv("inst1"); err != nil {
		t.Fatalf("DetachEnv returned error: %v", err)
	}
}

func TestUnitGetEnvNotAttached(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/attachments", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"attachments":[{"name":"att2","environment":"other"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetEnv("inst1"); err == nil {
		t.Fatal("expected error when env is not attached")
	}
}

func TestUnitGetEnvNoAttachments(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/attachments", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetEnv("inst1"); err == nil {
		t.Fatal("expected error when no attachments exist")
	}
}

func TestUnitReserveNatIP(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/natAddresses", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"name":"nat1"`) {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"name":"operations/6"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ReserveNatIP("inst1", "nat1"); err != nil {
		t.Fatalf("ReserveNatIP returned error: %v", err)
	}
}

func TestUnitActivateNatIP(t *testing.T) {
	called := false
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/natAddresses/", func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "nat1/:activate") {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"operations/7"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ActivateNatIP("inst1", "nat1"); err != nil {
		t.Fatalf("ActivateNatIP returned error: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
}

func TestUnitDeleteNatIP(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/natAddresses/nat1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"operations/8"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := DeleteNatIP("inst1", "nat1"); err != nil {
		t.Fatalf("DeleteNatIP returned error: %v", err)
	}
}

func TestUnitListNatIPs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(instBase+"/inst1/natAddresses", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"natAddresses":[{"name":"nat1"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := ListNatIPs("inst1")
	if err != nil {
		t.Fatalf("ListNatIPs returned error: %v", err)
	}
	if !strings.Contains(string(resp), "nat1") {
		t.Errorf("unexpected response: %s", resp)
	}
}
