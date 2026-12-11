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

package datastores

import (
	"internal/client/clienttest"
	"io"
	"net/http"
	"strings"
	"testing"
)

const dsPath = "/v1/organizations/test-org/analytics/datastores"

const dsList = `{"datastores":[{"self":"/organizations/test-org/analytics/datastores/abc123","displayName":"ds1","targetType":"gcs"}]}`

func TestUnitCreateGCS(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		for _, want := range []string{`"displayName":"ds1"`, `"bucketName":"b"`, `"path":"p"`} {
			if !strings.Contains(string(b), want) {
				t.Errorf("body %s missing %s", b, want)
			}
		}
		_, _ = w.Write([]byte(`{"displayName":"ds1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("ds1", "gcs", "proj", "b", "p", "", "")
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "ds1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateBigQuery(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"datasetName":"d"`) || !strings.Contains(string(b), `"tablePrefix":"t"`) {
			t.Errorf("unexpected body: %s", b)
		}
		_, _ = w.Write([]byte(`{"displayName":"bq"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("bq", "bigquery", "proj", "", "", "d", "t"); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
}

func TestUnitCreateValidation(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())

	if _, err := Create("ds1", "gcs", "proj", "", "", "", ""); err == nil {
		t.Error("expected error for gcs without bucket/path")
	}
	if _, err := Create("ds1", "bigquery", "proj", "", "", "", ""); err == nil {
		t.Error("expected error for bigquery without dataset/prefix")
	}
}

func TestUnitCreateError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":409,"message":"exists"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("ds1", "gcs", "proj", "b", "p", "", ""); err == nil {
		t.Fatal("expected error on 409, got nil")
	}
}

func TestUnitUpdate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath+"/abc123", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		_, _ = w.Write([]byte(`{"displayName":"ds1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Update("abc123", "ds1", "gcs", "proj", "b", "p", "", ""); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
}

func TestUnitTest(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath+":test", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		_, _ = w.Write([]byte(`{"state":"completed"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Test("", "ds1", "gcs", "proj", "b", "p", "", "")
	if err != nil {
		t.Fatalf("Test returned error: %v", err)
	}
	if !strings.Contains(string(resp), "completed") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath+"/abc123", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"displayName":"ds1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("abc123")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "ds1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath+"/", func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc(dsPath+"/abc123", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		_, _ = w.Write([]byte(`{"displayName":"ds1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("abc123"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if got := r.URL.Query().Get("targetType"); got != "gcs" {
			t.Errorf("targetType = %q, want gcs", got)
		}
		_, _ = w.Write([]byte(dsList))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := List("gcs")
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !strings.Contains(string(resp), "ds1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitListInvalidTargetType(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())

	if _, err := List("bogus"); err == nil {
		t.Fatal("expected error for invalid targetType")
	}
}

func TestUnitGetName(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(dsList))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetName("ds1")
	if err != nil {
		t.Fatalf("GetName returned error: %v", err)
	}
	if !strings.Contains(string(resp), "ds1") {
		t.Errorf("unexpected response: %s", resp)
	}
	if _, err := GetName("nope"); err == nil {
		t.Error("expected not-found error")
	}
}

func TestUnitGetNameEmptyList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetName("ds1"); err == nil {
		t.Fatal("expected error for empty list")
	}
}

func TestUnitGetVersion(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(dsPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(dsList))
	})
	clienttest.SetupMockClient(t, mux)

	v, err := GetVersion("ds1")
	if err != nil {
		t.Fatalf("GetVersion returned error: %v", err)
	}
	if v != "abc123" {
		t.Errorf("version = %q, want abc123", v)
	}
	if _, err := GetVersion("nope"); err == nil {
		t.Error("expected not-found error")
	}
}
