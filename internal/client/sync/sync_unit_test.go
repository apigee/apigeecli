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
package sync

import (
	"encoding/json"
	"internal/client/clienttest"
	"io"
	"net/http"
	"strings"
	"testing"
)

const (
	getPath = "/v1/organizations/test-org:getSyncAuthorization"
	setPath = "/v1/organizations/test-org:setSyncAuthorization"
)

// syncMux serves getSyncAuthorization with the given body and records the
// identities sent to setSyncAuthorization.
func syncMux(t *testing.T, getBody string, sent *[]string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc(getPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("get method = %s, want POST", r.Method)
		}
		_, _ = w.Write([]byte(getBody))
	})
	mux.HandleFunc(setPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("set method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		var ids iAMIdentities
		if err := json.Unmarshal(b, &ids); err != nil {
			t.Errorf("invalid set body %s: %v", b, err)
		}
		if sent != nil {
			*sent = ids.Identities
		}
		_, _ = w.Write(b)
	})
	return mux
}

func TestUnitGet(t *testing.T) {
	clienttest.SetupMockClient(t, syncMux(t, `{"identities":["serviceAccount:a@x.com"],"etag":"e"}`, nil))

	resp, err := Get()
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "a@x.com") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(getPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get(); err == nil {
		t.Fatal("expected error on 403, got nil")
	}
}

func TestUnitReset(t *testing.T) {
	var sent string
	mux := http.NewServeMux()
	mux.HandleFunc(setPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		_, _ = w.Write([]byte(`{"identities":[]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Reset(); err != nil {
		t.Fatalf("Reset returned error: %v", err)
	}
	if !strings.Contains(sent, `"identities":[]`) {
		t.Errorf("unexpected body: %s", sent)
	}
}

func TestUnitSetString(t *testing.T) {
	var sent []string
	clienttest.SetupMockClient(t, syncMux(t, `{"identities":["serviceAccount:a@x.com"]}`, &sent))

	if _, err := Set("b@x.com"); err != nil {
		t.Fatalf("Set returned error: %v", err)
	}
	if len(sent) != 2 || sent[0] != "serviceAccount:a@x.com" || sent[1] != "serviceAccount:b@x.com" {
		t.Errorf("sent identities = %v", sent)
	}
}

func TestUnitSetStringAlreadySet(t *testing.T) {
	clienttest.SetupMockClient(t, syncMux(t, `{"identities":["serviceAccount:a@x.com"]}`, nil))

	if _, err := Set("a@x.com"); err == nil {
		t.Fatal("expected error for duplicate identity")
	}
}

func TestUnitSetStringSlice(t *testing.T) {
	var sent []string
	clienttest.SetupMockClient(t, syncMux(t, `{"identities":[]}`, &sent))

	if _, err := Set([]string{"a@x.com", "serviceAccount:b@x.com"}); err != nil {
		t.Fatalf("Set returned error: %v", err)
	}
	if len(sent) != 2 || sent[0] != "serviceAccount:a@x.com" || sent[1] != "serviceAccount:b@x.com" {
		t.Errorf("sent identities = %v", sent)
	}
}

func TestUnitSetUnsupportedType(t *testing.T) {
	clienttest.SetupMockClient(t, syncMux(t, `{"identities":[]}`, nil))

	if _, err := Set(42); err == nil {
		t.Fatal("expected error for unsupported identity type")
	}
}

func TestUnitSetGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(getPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Set("a@x.com"); err == nil {
		t.Fatal("expected error when get fails")
	}
}

func TestUnitSetList(t *testing.T) {
	var sent []string
	clienttest.SetupMockClient(t, syncMux(t, `{"identities":["serviceAccount:a@x.com"]}`, &sent))

	if _, err := SetList([]string{"b@x.com", "c@x.com"}); err != nil {
		t.Fatalf("SetList returned error: %v", err)
	}
	if len(sent) != 3 || sent[2] != "serviceAccount:c@x.com" {
		t.Errorf("sent identities = %v", sent)
	}
}

func TestUnitRemove(t *testing.T) {
	var sent []string
	clienttest.SetupMockClient(t, syncMux(t, `{"identities":["serviceAccount:a@x.com","serviceAccount:b@x.com"]}`, &sent))

	if _, err := Remove("a@x.com"); err != nil {
		t.Fatalf("Remove returned error: %v", err)
	}
	if len(sent) != 1 || sent[0] != "serviceAccount:b@x.com" {
		t.Errorf("sent identities = %v", sent)
	}
}

func TestUnitRemoveNotFound(t *testing.T) {
	clienttest.SetupMockClient(t, syncMux(t, `{"identities":["serviceAccount:a@x.com"]}`, nil))

	if _, err := Remove("zzz@x.com"); err == nil {
		t.Fatal("expected error when identity not found")
	}
}

func TestUnitRemoveEmpty(t *testing.T) {
	clienttest.SetupMockClient(t, syncMux(t, `{}`, nil))

	if _, err := Remove("a@x.com"); err == nil {
		t.Fatal("expected error when no identities set")
	}
}

func TestUnitValidate(t *testing.T) {
	if got := validate("a@x.com"); got != "serviceAccount:a@x.com" {
		t.Errorf("validate = %q", got)
	}
	if got := validate("serviceAccount:a@x.com"); got != "serviceAccount:a@x.com" {
		t.Errorf("validate = %q", got)
	}
}
