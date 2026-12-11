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

package apidocs

import (
	"encoding/base64"
	"encoding/json"
	"internal/client/clienttest"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	docsBasePath = "/v1/organizations/test-org/sites/site1/apidocs"
	sitesPath    = "/v1/organizations/test-org/sites"
)

func readJSONBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read body: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Errorf("bad request JSON %q: %v", b, err)
	}
	return out
}

func errorServer(t *testing.T) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)
}

func TestUnitCreate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		body := readJSONBody(t, r)
		if body["siteId"] != "site1" || body["title"] != "My Doc" || body["apiProductName"] != "prod1" ||
			body["description"] != "desc" || body["imageUrl"] != "https://img" {
			t.Errorf("unexpected body: %v", body)
		}
		if body["published"] != true || body["anonAllowed"] != false || body["requireCallbackUrl"] != true {
			t.Errorf("unexpected bool fields: %v", body)
		}
		if ids, _ := body["categoryIds"].([]any); len(ids) != 2 {
			t.Errorf("categoryIds = %v", body["categoryIds"])
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"id":"42"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("site1", "My Doc", "desc", "true", "false", "prod1", "true",
		"https://img", []string{"c1", "c2"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), `"id":"42"`) {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateMinimal(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(t, r)
		if len(body) != 3 {
			t.Errorf("expected only siteId, title, apiProductName: %v", body)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("site1", "t", "", "", "", "p", "", "", nil); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
}

func TestUnitCreateError(t *testing.T) {
	errorServer(t)
	if _, err := Create("site1", "t", "", "", "", "p", "", "", nil); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitUpdate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.URL.Path != docsBasePath+"/42" {
			t.Errorf("path = %s", r.URL.Path)
		}
		body := readJSONBody(t, r)
		if body["title"] != "New" {
			t.Errorf("unexpected body: %v", body)
		}
		_, _ = w.Write([]byte(`{"data":{"id":"42"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Update("site1", "42", "New", "", "", "", "prod1", "", "", nil); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
}

func TestUnitUpdateError(t *testing.T) {
	errorServer(t)
	if _, err := Update("site1", "42", "t", "", "", "", "p", "", "", nil); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != docsBasePath+"/42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":{"id":"42"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("site1", "42")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "42") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("site1", "missing"); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitGetDocumentation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != docsBasePath+"/42/documentation" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":{"oasDocumentation":{"format":"YAML"}}}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetDocumentation("site1", "42")
	if err != nil {
		t.Fatalf("GetDocumentation returned error: %v", err)
	}
	if !strings.Contains(string(resp), "oasDocumentation") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetDocumentationError(t *testing.T) {
	errorServer(t)
	if _, err := GetDocumentation("site1", "42"); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("pageSize") != "20" || q.Get("pageToken") != "tok" {
			t.Errorf("query = %v", q)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"1"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List("site1", 20, "tok"); err != nil {
		t.Fatalf("List returned error: %v", err)
	}
}

func TestUnitListNoParams(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List("site1", -1, ""); err != nil {
		t.Fatalf("List returned error: %v", err)
	}
}

func TestUnitListError(t *testing.T) {
	errorServer(t)
	if _, err := List("site1", -1, ""); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitDelete(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != docsBasePath+"/42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"success"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("site1", "42"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
}

func TestUnitDeleteError(t *testing.T) {
	errorServer(t)
	if _, err := Delete("site1", "42"); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitGetByTitle(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("pageToken") == "" {
			_, _ = w.Write([]byte(`{"data":[{"id":"1","title":"first"}],"nextPageToken":"p2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"2","title":"second"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetByTitle("site1", "second")
	if err != nil {
		t.Fatalf("GetByTitle returned error: %v", err)
	}
	var d data
	if err := json.Unmarshal(resp, &d); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if d.ID != "2" || d.Title != "second" {
		t.Errorf("got %+v", d)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 (pagination)", calls)
	}
}

func TestUnitGetByTitleNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"1","title":"first"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetByTitle("site1", "nope"); err == nil || !strings.Contains(err.Error(), "unable to find") {
		t.Fatalf("expected not-found error, got %v", err)
	}
}

func TestUnitGetByTitleErrors(t *testing.T) {
	errorServer(t)
	if _, err := GetByTitle("site1", "x"); err == nil {
		t.Error("expected error on 500")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})
	clienttest.SetupMockClient(t, mux)
	if _, err := GetByTitle("site1", "x"); err == nil {
		t.Error("expected unmarshal error")
	}
}

func TestUnitUpdateDocumentationOAS(t *testing.T) {
	spec := []byte("openapi: 3.0.0")
	called := false
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodPatch || r.URL.Path != docsBasePath+"/42/documentation" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body := readJSONBody(t, r)
		oas, _ := body["oasDocumentation"].(map[string]any)
		s, _ := oas["spec"].(map[string]any)
		if s["displayName"] != "spec.yaml" {
			t.Errorf("displayName = %v", s["displayName"])
		}
		dec, err := base64.StdEncoding.DecodeString(s["contents"].(string))
		if err != nil || string(dec) != string(spec) {
			t.Errorf("contents = %q (err %v)", dec, err)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := UpdateDocumentation("site1", "42", "spec.yaml", spec, nil, ""); err != nil {
		t.Fatalf("UpdateDocumentation returned error: %v", err)
	}
	if !called {
		t.Error("server was not called")
	}
}

func TestUnitUpdateDocumentationGraphQL(t *testing.T) {
	schema := []byte("type Query { a: Int }")
	called := false
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		called = true
		body := readJSONBody(t, r)
		gql, _ := body["graphqlDocumentation"].(map[string]any)
		if gql["endpointUri"] != "https://gql.example.com" {
			t.Errorf("endpointUri = %v", gql["endpointUri"])
		}
		s, _ := gql["schema"].(map[string]any)
		dec, _ := base64.StdEncoding.DecodeString(s["contents"].(string))
		if string(dec) != string(schema) {
			t.Errorf("schema contents = %q", dec)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := UpdateDocumentation("site1", "42", "schema.graphql", nil, schema, "https://gql.example.com"); err != nil {
		t.Fatalf("UpdateDocumentation returned error: %v", err)
	}
	if !called {
		t.Error("server was not called")
	}
}

func TestUnitGetArrayStr(t *testing.T) {
	cases := map[string][]string{
		"":          {},
		"a":         {"a"},
		`a","b`:     {"a", "b"},
		`a","b","c`: {"a", "b", "c"},
	}
	for want, in := range cases {
		if got := getArrayStr(in); got != want {
			t.Errorf("getArrayStr(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestUnitReadAPIDocsDataFile(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	if err := os.WriteFile(good, []byte(`[{"id":"1","title":"a","published":true}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readAPIDocsDataFile(good)
	if err != nil || len(got) != 1 || got[0].ID != "1" || !got[0].Published {
		t.Fatalf("got %+v, err %v", got, err)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readAPIDocsDataFile(bad); err == nil {
		t.Error("expected error for invalid JSON")
	}
	if _, err := readAPIDocsDataFile(filepath.Join(dir, "none.json")); err == nil {
		t.Error("expected error for missing file")
	}
}

func TestUnitReadAPIDocumentationFile(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	content := `{"status":"success","data":{"oasDocumentation":{"spec":{"displayName":"s","contents":"abc"},"format":"YAML"}}}`
	if err := os.WriteFile(good, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readAPIDocumentationFile(good)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Data.OasDocumentation == nil || got.Data.OasDocumentation.Spec.DisplayName != "s" {
		t.Errorf("got %+v", got)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readAPIDocumentationFile(bad); err == nil {
		t.Error("expected error for invalid JSON")
	}
	if _, err := readAPIDocumentationFile(filepath.Join(dir, "none.json")); err == nil {
		t.Error("expected error for missing file")
	}
}

func TestUnitExport(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(sitesPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"site1"}]}`))
	})
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"7","title":"doc7"}]}`))
	})
	mux.HandleFunc(docsBasePath+"/7/documentation", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"oasDocumentation":{"format":"YAML"}}}`))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	if err := Export(dir); err != nil {
		t.Fatalf("Export returned error: %v", err)
	}
	siteFile, err := os.ReadFile(filepath.Join(dir, "site__site1.json"))
	if err != nil {
		t.Fatalf("site file missing: %v", err)
	}
	if !strings.Contains(string(siteFile), "doc7") {
		t.Errorf("site file content = %s", siteFile)
	}
	if _, err := os.Stat(filepath.Join(dir, "apidocs__site1__7.json")); err != nil {
		t.Errorf("documentation file missing: %v", err)
	}
}

func TestUnitExportErrors(t *testing.T) {
	errorServer(t)
	if err := Export(t.TempDir()); err == nil {
		t.Error("expected error when listing sites fails")
	}

	mux := http.NewServeMux()
	mux.HandleFunc(sitesPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"site1"}]}`))
	})
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	clienttest.SetupMockClient(t, mux)
	if err := Export(t.TempDir()); err == nil {
		t.Error("expected error when listing apidocs fails")
	}
}

func TestUnitImport(t *testing.T) {
	var created map[string]any
	patched := false
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		created = readJSONBody(t, r)
		_, _ = w.Write([]byte(`{"data":{"id":"99"}}`))
	})
	mux.HandleFunc(docsBasePath+"/99/documentation", func(w http.ResponseWriter, r *http.Request) {
		patched = true
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s, want PATCH", r.Method)
		}
		body := readJSONBody(t, r)
		if _, ok := body["oasDocumentation"]; !ok {
			t.Errorf("expected oasDocumentation in body: %v", body)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("site__site1.json", `[{"id":"7","title":"doc7","apiProductName":"prod1","published":true}]`)
	write("apidocs__site1__7.json", `{"data":{"oasDocumentation":{"spec":{"displayName":"s","contents":"abc"}}}}`)

	if err := Import("site1", "", dir); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if created["title"] != "doc7" || created["published"] != true {
		t.Errorf("created body = %v", created)
	}
	if !patched {
		t.Error("documentation PATCH was not sent")
	}
}

func TestUnitImportGraphQLAndSrcSiteID(t *testing.T) {
	patched := false
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"id":"99"}}`))
	})
	mux.HandleFunc(docsBasePath+"/99/documentation", func(w http.ResponseWriter, r *http.Request) {
		patched = true
		body := readJSONBody(t, r)
		if _, ok := body["graphqlDocumentation"]; !ok {
			t.Errorf("expected graphqlDocumentation in body: %v", body)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site__srcsite.json"), []byte(`[{"id":"7","title":"g","apiProductName":"p"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "apidocs__srcsite__7.json"),
		[]byte(`{"data":{"graphqlDocumentation":{"endpointUri":"https://g","schema":{"displayName":"s","contents":"type Q{a:Int}"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import("site1", "srcsite", dir); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if !patched {
		t.Error("documentation PATCH was not sent")
	}
}

func TestUnitImportErrors(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	dir := t.TempDir()
	if err := Import("site1", "", dir); err == nil {
		t.Error("expected error for missing site file")
	}

	if err := os.WriteFile(filepath.Join(dir, "site__site1.json"), []byte(`[{"id":"7","title":"d","apiProductName":"p"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	// create fails -> aggregated error
	errorServer(t)
	if err := Import("site1", "", dir); err == nil {
		t.Error("expected aggregated error when create fails")
	}
}

func TestUnitImportMissingDocumentationFile(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(docsBasePath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"id":"99"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site__site1.json"), []byte(`[{"id":"7","title":"d","apiProductName":"p"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Import("site1", "", dir); err == nil {
		t.Fatal("expected error for missing documentation file")
	}
}
