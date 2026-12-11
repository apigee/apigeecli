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

package keyaliases_test

import (
	"encoding/json"
	"internal/client/clienttest"
	"internal/client/keyaliases"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const aliasBasePath = "/v1/organizations/test-org/environments/test-env/keystores/ks/aliases"

func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func unexpectedRequest(t *testing.T) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s %s", r.Method, r.URL)
	})
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`["a1","a2"]`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := keyaliases.List("ks")
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	var out []string
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if len(out) != 2 || out[0] != "a1" {
		t.Errorf("unexpected response: %v", out)
	}
}

func TestUnitListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := keyaliases.List("missing"); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != aliasBasePath+"/alias1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"alias":"alias1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := keyaliases.Get("ks", "alias1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "alias1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := keyaliases.Get("ks", "missing"); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != aliasBasePath+"/alias1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"alias":"alias1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := keyaliases.Delete("ks", "alias1"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
}

func TestUnitDeleteError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := keyaliases.Delete("ks", "missing"); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitCreateCSR(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != aliasBasePath+"/alias1/csr" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte("-----BEGIN CERTIFICATE REQUEST-----"))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := keyaliases.CreateCSR("ks", "alias1")
	if err != nil {
		t.Fatalf("CreateCSR returned error: %v", err)
	}
	if !strings.Contains(string(resp), "CERTIFICATE REQUEST") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateCSRError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := keyaliases.CreateCSR("ks", "alias1"); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitGetCert(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != aliasBasePath+"/alias1/certificate" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte("CERTDATA"))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	if err := keyaliases.GetCert("ks", "alias1", dir); err != nil {
		t.Fatalf("GetCert returned error: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "alias1.crt"))
	if err != nil {
		t.Fatalf("cert file missing: %v", err)
	}
	if string(got) != "CERTDATA" {
		t.Errorf("cert content = %q", got)
	}
}

func TestUnitGetCertError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if err := keyaliases.GetCert("ks", "missing", t.TempDir()); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitGetCertBadFolder(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("CERT-DATA"))
	})
	clienttest.SetupMockClient(t, mux)

	// GetCert now downloads to CWD then moves to folder.
	// A non-existent folder path should not cause the cert to be lost.
	origDir, _ := os.Getwd()
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)
	defer os.Chdir(origDir)

	badFolder := filepath.Join(t.TempDir(), "no", "such", "deeply", "nested")
	err := keyaliases.GetCert("ks", "alias1", badFolder)
	// The folder gets created by MkdirAll, so this should succeed
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUnitExportCerts(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`["one","two"]`))
	})
	mux.HandleFunc(aliasBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("CERT-" + filepath.Base(filepath.Dir(r.URL.Path))))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	if err := keyaliases.ExportCerts(dir, "ks"); err != nil {
		t.Fatalf("ExportCerts returned error: %v", err)
	}
	for _, n := range []string{"one", "two"} {
		got, err := os.ReadFile(filepath.Join(dir, n+".crt"))
		if err != nil {
			t.Fatalf("cert %s missing: %v", n, err)
		}
		if string(got) != "CERT-"+n {
			t.Errorf("cert %s content = %q", n, got)
		}
	}
}

func TestUnitExportCertsListError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if err := keyaliases.ExportCerts(t.TempDir(), "ks"); err == nil {
		t.Fatal("expected error when list fails")
	}
}

func TestUnitExportCertsBadJSON(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"not":"an array"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if err := keyaliases.ExportCerts(t.TempDir(), "ks"); err == nil {
		t.Fatal("expected unmarshal error")
	}
}

func TestUnitCreateOrUpdateSelfSigned(t *testing.T) {
	var gotBody map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		q := r.URL.Query()
		if q.Get("format") != "selfsignedcert" || q.Get("alias") != "alias1" {
			t.Errorf("query = %v", q)
		}
		if q.Get("ignoreNewlineValidation") != "true" || q.Get("ignoreExpiryValidation") != "true" {
			t.Errorf("ignore flags missing: %v", q)
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &gotBody); err != nil {
			t.Errorf("bad request JSON: %v", err)
		}
		_, _ = w.Write([]byte(`{"alias":"alias1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeTempFile(t, "ss.json", `{"subject":{"commonName":"example.com"}}`)
	if _, err := keyaliases.CreateOrUpdateSelfSigned("ks", "alias1", false, true, true, f); err != nil {
		t.Fatalf("CreateOrUpdateSelfSigned returned error: %v", err)
	}
	// defaults are applied
	if gotBody["sigAlg"] != "SHA256withRSA" || gotBody["keySize"] != "2048" || gotBody["certValidityInDays"] != "365" {
		t.Errorf("defaults not applied: %v", gotBody)
	}
}

func TestUnitCreateOrUpdateSelfSignedUpdate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		q := r.URL.Query()
		if q.Get("ignoreNewlineValidation") != "" || q.Get("ignoreExpiryValidation") != "" {
			t.Errorf("unexpected ignore flags: %v", q)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeTempFile(t, "ss.json", `{"keySize":"4096","sigAlg":"SHA512withRSA","subject":{"commonName":"example.com"}}`)
	if _, err := keyaliases.CreateOrUpdateSelfSigned("ks", "alias1", true, false, false, f); err != nil {
		t.Fatalf("CreateOrUpdateSelfSigned returned error: %v", err)
	}
}

func TestUnitCreateOrUpdateSelfSignedErrors(t *testing.T) {
	clienttest.SetupMockClient(t, unexpectedRequest(t))

	if _, err := keyaliases.CreateOrUpdateSelfSigned("ks", "a", false, false, false,
		filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("expected error for missing file")
	}
	bad := writeTempFile(t, "bad.json", `not json`)
	if _, err := keyaliases.CreateOrUpdateSelfSigned("ks", "a", false, false, false, bad); err == nil {
		t.Error("expected error for invalid JSON")
	}
	noCN := writeTempFile(t, "nocn.json", `{"subject":{"org":"x"}}`)
	if _, err := keyaliases.CreateOrUpdateSelfSigned("ks", "a", false, false, false, noCN); err == nil ||
		!strings.Contains(err.Error(), "commonName") {
		t.Errorf("expected commonName error, got %v", err)
	}
}

func TestUnitCreateOrUpdateSelfSignedServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	clienttest.SetupMockClient(t, mux)

	f := writeTempFile(t, "ss.json", `{"subject":{"commonName":"example.com"}}`)
	if _, err := keyaliases.CreateOrUpdateSelfSigned("ks", "a", false, false, false, f); err == nil {
		t.Fatal("expected error on 400")
	}
}

func TestUnitCreateOrUpdatePfx(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		q := r.URL.Query()
		if q.Get("format") != "pkcs12" || q.Get("alias") != "alias1" || q.Get("password") != "secret" {
			t.Errorf("query = %v", q)
		}
		if q.Get("ignoreNewlineValidation") != "true" || q.Get("ignoreExpiryValidation") != "true" {
			t.Errorf("ignore flags missing: %v", q)
		}
		_, _ = w.Write([]byte(`{"alias":"alias1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeTempFile(t, "cert.pfx", "pfxdata")
	if _, err := keyaliases.CreateOrUpdatePfx("ks", "alias1", false, true, true, f, "secret"); err != nil {
		t.Fatalf("CreateOrUpdatePfx returned error: %v", err)
	}
}

func TestUnitCreateOrUpdatePfxUpdate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.URL.Path != aliasBasePath+"/alias1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("alias") != "" {
			t.Errorf("alias query should be unset on update")
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeTempFile(t, "cert.pfx", "pfxdata")
	if _, err := keyaliases.CreateOrUpdatePfx("ks", "alias1", true, false, false, f, "secret"); err != nil {
		t.Fatalf("CreateOrUpdatePfx returned error: %v", err)
	}
}

func TestUnitCreateOrUpdatePfxValidation(t *testing.T) {
	clienttest.SetupMockClient(t, unexpectedRequest(t))

	if _, err := keyaliases.CreateOrUpdatePfx("ks", "a", false, false, false, "", "pw"); err == nil {
		t.Error("expected error for empty pfxFile")
	}
	if _, err := keyaliases.CreateOrUpdatePfx("ks", "a", false, false, false, "f.pfx", ""); err == nil {
		t.Error("expected error for empty password")
	}
	if _, err := keyaliases.CreateOrUpdatePfx("ks", "a", false, false, false,
		filepath.Join(t.TempDir(), "missing.pfx"), "pw"); err == nil {
		t.Error("expected error for missing file")
	}
}

func TestUnitCreateOrUpdateKeyCert(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("format") != "keycertfile" || q.Get("alias") != "alias1" {
			t.Errorf("query = %v", q)
		}
		if q.Has("password") {
			t.Errorf("password should not be set: %v", q)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart parse: %v", err)
			return
		}
		if _, ok := r.MultipartForm.File["certFile"]; !ok {
			t.Errorf("certFile part missing")
		}
		if _, ok := r.MultipartForm.File["keyFile"]; !ok {
			t.Errorf("keyFile part missing")
		}
		_, _ = w.Write([]byte(`{"alias":"alias1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	cert := writeTempFile(t, "cert.pem", "CERT")
	key := writeTempFile(t, "key.pem", "KEY")
	if _, err := keyaliases.CreateOrUpdateKeyCert("ks", "alias1", false, false, false, cert, key, ""); err != nil {
		t.Fatalf("CreateOrUpdateKeyCert returned error: %v", err)
	}
}

func TestUnitCreateOrUpdateKeyCertNoKeyFile(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(aliasBasePath, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("password"); got != "pw" {
			t.Errorf("password = %q", got)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart parse: %v", err)
			return
		}
		if _, ok := r.MultipartForm.File["keyFile"]; ok {
			t.Errorf("keyFile part should be absent")
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	cert := writeTempFile(t, "cert.pem", "CERT")
	if _, err := keyaliases.CreateOrUpdateKeyCert("ks", "alias1", false, false, false, cert, "", "pw"); err != nil {
		t.Fatalf("CreateOrUpdateKeyCert returned error: %v", err)
	}
}

func TestUnitCreateOrUpdateKeyCertValidation(t *testing.T) {
	clienttest.SetupMockClient(t, unexpectedRequest(t))

	if _, err := keyaliases.CreateOrUpdateKeyCert("ks", "a", false, false, false, "", "", ""); err == nil {
		t.Error("expected error for empty certFile")
	}
	if _, err := keyaliases.CreateOrUpdateKeyCert("ks", "a", false, false, false,
		filepath.Join(t.TempDir(), "missing.pem"), "", ""); err == nil {
		t.Error("expected error for missing file")
	}
}
