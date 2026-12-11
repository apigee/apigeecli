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

package flowhooks

import (
	"encoding/json"
	"internal/client/clienttest"
	"net/http"
	"strings"
	"testing"
)

const unitBasePath = "/v1/organizations/test-org/environments/test-env/flowhooks"

// unitServe starts a mock server that checks the method and path of every
// request and replies with the given status and body.
func unitServe(t *testing.T, wantMethod, wantPath string, code int, body string) {
	t.Helper()
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != wantMethod {
			t.Errorf("method = %s, want %s", r.Method, wantMethod)
		}
		if r.URL.Path != wantPath {
			t.Errorf("path = %s, want %s", r.URL.Path, wantPath)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath, h)
	mux.HandleFunc(unitBasePath+"/", h)
	clienttest.SetupMockClient(t, mux)
}

func unitWantBody(t *testing.T, got []byte, want string) {
	t.Helper()
	if !strings.Contains(string(got), want) {
		t.Errorf("response = %s, want it to contain %s", got, want)
	}
}

func TestUnitGet(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath+"/PreProxyFlowHook", http.StatusOK, `{"flowHookPoint":"PreProxyFlowHook","sharedFlow":"sf1"}`)

	resp, err := Get("PreProxyFlowHook")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	unitWantBody(t, resp, `"sharedFlow":"sf1"`)
}

func TestUnitGetError(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath+"/PreProxyFlowHook", http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := Get("PreProxyFlowHook"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitList(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusOK, `["PreProxyFlowHook","PostProxyFlowHook"]`)

	resp, err := List()
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	unitWantBody(t, resp, `"PostProxyFlowHook"`)
}

func TestUnitListError(t *testing.T) {
	unitServe(t, http.MethodGet, unitBasePath, http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := List(); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitAttach(t *testing.T) {
	var got map[string]any
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.URL.Path != unitBasePath+"/PreProxyFlowHook" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("bad request JSON: %v", err)
		}
		_, _ = w.Write([]byte(`{"flowHookPoint":"PreProxyFlowHook","sharedFlow":"sf1"}`))
	}
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath+"/", h)
	clienttest.SetupMockClient(t, mux)

	cont := true
	resp, err := Attach("PreProxyFlowHook", "my hook", "sf1", &cont)
	if err != nil {
		t.Fatalf("Attach returned error: %v", err)
	}
	unitWantBody(t, resp, `"sf1"`)
	if got["flowHookPoint"] != "PreProxyFlowHook" || got["description"] != "my hook" ||
		got["sharedFlow"] != "sf1" || got["continueOnError"] != true {
		t.Errorf("unexpected payload: %v", got)
	}
}

func TestUnitAttachMinimal(t *testing.T) {
	var got map[string]any
	h := func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("bad request JSON: %v", err)
		}
		_, _ = w.Write([]byte(`{}`))
	}
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath+"/", h)
	clienttest.SetupMockClient(t, mux)

	if _, err := Attach("PostProxyFlowHook", "", "sf2", nil); err != nil {
		t.Fatalf("Attach returned error: %v", err)
	}
	if len(got) != 2 || got["flowHookPoint"] != "PostProxyFlowHook" || got["sharedFlow"] != "sf2" {
		t.Errorf("unexpected payload: %v", got)
	}
}

func TestUnitAttachContinueOnErrorFalse(t *testing.T) {
	var got map[string]any
	h := func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{}`))
	}
	mux := http.NewServeMux()
	mux.HandleFunc(unitBasePath+"/", h)
	clienttest.SetupMockClient(t, mux)

	cont := false
	if _, err := Attach("PreProxyFlowHook", "", "sf1", &cont); err != nil {
		t.Fatalf("Attach returned error: %v", err)
	}
	if v, ok := got["continueOnError"]; !ok || v != false {
		t.Errorf("continueOnError = %v (present=%v), want false", v, ok)
	}
}

func TestUnitAttachError(t *testing.T) {
	unitServe(t, http.MethodPut, unitBasePath+"/PreProxyFlowHook", http.StatusBadRequest, `{"error":{"code":400,"message":"bad"}}`)

	if _, err := Attach("PreProxyFlowHook", "", "sf1", nil); err == nil {
		t.Fatal("expected error on 400, got nil")
	}
}

func TestUnitDetach(t *testing.T) {
	unitServe(t, http.MethodDelete, unitBasePath+"/PreProxyFlowHook", http.StatusOK, `{"flowHookPoint":"PreProxyFlowHook"}`)

	resp, err := Detach("PreProxyFlowHook")
	if err != nil {
		t.Fatalf("Detach returned error: %v", err)
	}
	unitWantBody(t, resp, `"PreProxyFlowHook"`)
}

func TestUnitDetachError(t *testing.T) {
	unitServe(t, http.MethodDelete, unitBasePath+"/PreProxyFlowHook", http.StatusNotFound, `{"error":{"code":404,"message":"not found"}}`)

	if _, err := Detach("PreProxyFlowHook"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}
