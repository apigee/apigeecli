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

package hub

import (
	"encoding/json"
	"internal/client/clienttest"
	"io"
	"net/http"
	"strings"
	"testing"
)

const hubBasePath = "/v1/projects/test-project/locations/test-region"

func TestUnitGetApi(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(hubBasePath+"/apis/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != hubBasePath+"/apis/test-api" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"test-api","displayName":"Test API"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetApi("test-api")
	if err != nil {
		t.Fatalf("GetApi returned error: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if out["name"] != "test-api" || out["displayName"] != "Test API" {
		t.Errorf("unexpected response: %v", out)
	}
}

func TestUnitGetApiNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(hubBasePath+"/apis/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetApi("missing"); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestUnitListApi(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(hubBasePath+"/apis", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		q := r.URL.Query()
		if q.Get("filter") != "" || q.Get("pageSize") != "" || q.Get("pageToken") != "" {
			t.Errorf("unexpected query params: %v", q)
		}
		_, _ = w.Write([]byte(`{"apis":[{"name":"a1"},{"name":"a2"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := ListApi("", -1, "")
	if err != nil {
		t.Fatalf("ListApi returned error: %v", err)
	}
	var out struct {
		Apis []map[string]string `json:"apis"`
	}
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad response JSON: %v", err)
	}
	if len(out.Apis) != 2 {
		t.Errorf("got %d apis, want 2", len(out.Apis))
	}
}

func TestUnitListApiWithParams(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(hubBasePath+"/apis", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		want := map[string]string{"filter": "displayName=x", "pageSize": "25", "pageToken": "tok"}
		for k, v := range want {
			if q.Get(k) != v {
				t.Errorf("query %s = %q, want %q", k, q.Get(k), v)
			}
		}
		_, _ = w.Write([]byte(`{"apis":[]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ListApi("displayName=x", 25, "tok"); err != nil {
		t.Fatalf("ListApi returned error: %v", err)
	}
}

func TestUnitListApiError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(hubBasePath+"/apis", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"boom"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ListApi("", -1, ""); err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}

func TestUnitDeleteApi(t *testing.T) {
	for _, force := range []bool{false, true} {
		want := "false"
		if force {
			want = "true"
		}
		mux := http.NewServeMux()
		mux.HandleFunc(hubBasePath+"/apis/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodDelete {
				t.Errorf("method = %s, want DELETE", r.Method)
			}
			if r.URL.Path != hubBasePath+"/apis/test-api" {
				t.Errorf("path = %s", r.URL.Path)
			}
			if got := r.URL.Query().Get("force"); got != want {
				t.Errorf("force = %q, want %q", got, want)
			}
			_, _ = w.Write([]byte(`{}`))
		})
		clienttest.SetupMockClient(t, mux)

		if _, err := DeleteApi("test-api", force); err != nil {
			t.Fatalf("DeleteApi(force=%v) returned error: %v", force, err)
		}
	}
}

func TestUnitDeleteApiNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(hubBasePath+"/apis/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := DeleteApi("missing", false); err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

type recorded struct {
	method string
	path   string
	query  string
	body   string
}

// recordingServer replies with status/resp to every request and records each one.
func recordingServer(t *testing.T, status int, resp string) *[]recorded {
	t.Helper()
	reqs := &[]recorded{}
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*reqs = append(*reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		w.WriteHeader(status)
		_, _ = w.Write([]byte(resp))
	}))
	return reqs
}

func expectReq(t *testing.T, reqs *[]recorded, idx int, method, path string) recorded {
	t.Helper()
	if len(*reqs) <= idx {
		t.Fatalf("got %d requests, want at least %d", len(*reqs), idx+1)
	}
	r := (*reqs)[idx]
	if r.method != method {
		t.Errorf("request %d method = %s, want %s", idx, r.method, method)
	}
	if r.path != path {
		t.Errorf("request %d path = %s, want %s", idx, r.path, path)
	}
	return r
}

func expectQuery(t *testing.T, r recorded, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(r.query, w) {
			t.Errorf("query %q missing %q", r.query, w)
		}
	}
}

func TestUnitCreateApi(t *testing.T) {
	reqs := recordingServer(t, 200, `{"name":"a1"}`)
	if _, err := CreateApi("a1", []byte(`{"displayName":"A1"}`)); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, hubBasePath+"/apis")
	expectQuery(t, r, "apiId=a1")
	if r.body != `{"displayName":"A1"}` {
		t.Errorf("body = %s", r.body)
	}
}

func TestUnitCreateApiError(t *testing.T) {
	recordingServer(t, 409, `{"error":{"code":409}}`)
	if _, err := CreateApi("a1", []byte(`{}`)); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitUpdateApi(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := UpdateApi("a1", []byte(`{"description":"d"}`)); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPatch, hubBasePath+"/apis/a1")
	expectQuery(t, r, "updateMask=")
	if r.body != `{"description":"d"}` {
		t.Errorf("body = %s", r.body)
	}
}

func TestUnitListApiQuery(t *testing.T) {
	reqs := recordingServer(t, 200, `{"apis":[]}`)
	if _, err := ListApi("displayName=x", 5, "tok"); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodGet, hubBasePath+"/apis")
	expectQuery(t, r, "filter=displayName%3Dx", "pageSize=5", "pageToken=tok")
	if _, err := ListApi("", -1, ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	if r := expectReq(t, reqs, 1, http.MethodGet, hubBasePath+"/apis"); r.query != "" {
		t.Errorf("query = %q, want empty", r.query)
	}
}

func TestUnitDeleteApiForce(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := DeleteApi("a1", true); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodDelete, hubBasePath+"/apis/a1")
	expectQuery(t, r, "force=true")
}

func TestUnitApiVersionCRUD(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := hubBasePath + "/apis/a1/versions"

	if _, err := CreateApiVersion("v1", "a1", []byte(`{"displayName":"V1"}`)); err != nil {
		t.Fatal(err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, base)
	expectQuery(t, r, "versionId=v1")

	if _, err := CreateApiVersion("", "a1", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if r := expectReq(t, reqs, 1, http.MethodPost, base); r.query != "" {
		t.Errorf("query = %q, want empty", r.query)
	}

	if _, err := GetApiVersion("v1", "a1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 2, http.MethodGet, base+"/v1")

	if _, err := ListApiVersions("a1", "", -1, ""); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 3, http.MethodGet, base)

	if _, err := DeleteApiVersion("v1", "a1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 4, http.MethodDelete, base+"/v1")
}

func TestUnitGetApiVersionNotFound(t *testing.T) {
	recordingServer(t, 404, `{"error":{"code":404}}`)
	if _, err := GetApiVersion("v1", "a1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitUpdateApiVersion(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	_, err := UpdateApiVersion("v1", "a1", []byte(`{"displayName":"x","description":"y","lifecycle":{}}`))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPatch, hubBasePath+"/apis/a1/versions/v1")
	expectQuery(t, r, "updateMask=displayName%2Cdescription%2Clifecycle")
}

func TestUnitUpdateApiVersionErrors(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := UpdateApiVersion("v1", "a1", []byte(`{}`)); err == nil {
		t.Error("expected error for empty update mask")
	}
	if _, err := UpdateApiVersion("v1", "a1", []byte(`nope`)); err == nil {
		t.Error("expected error for bad JSON")
	}
	if len(*reqs) != 0 {
		t.Errorf("expected no requests, got %d", len(*reqs))
	}
}

func TestUnitApiVersionSpecs(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := hubBasePath + "/apis/a1/versions/v1"

	if _, err := CreateApiVersionsSpec("a1", "v1", "s1", "Spec", []byte("openapi: 3.0.0"), "application/yaml", "", ""); err != nil {
		t.Fatal(err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, base+"/specs")
	expectQuery(t, r, "specId=s1")
	if !strings.Contains(r.body, `"mimeType":"application/yaml"`) || !strings.Contains(r.body, `"contents"`) {
		t.Errorf("body = %s", r.body)
	}

	if _, err := GetApiVersionSpec("a1", "v1", "s1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 1, http.MethodGet, base+"/specs/s1")

	if _, err := GetApiVersionsSpecContents("a1", "v1", "s1"); err != nil {
		t.Fatal(err)
	}
	if len(*reqs) != 3 {
		t.Fatalf("got %d requests", len(*reqs))
	}
	if !strings.HasPrefix((*reqs)[2].path, base+"/specs/s1/") {
		t.Errorf("contents path = %s", (*reqs)[2].path)
	}

	if _, err := ListApiVersionSpecs("a1", "v1", "", -1, ""); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 3, http.MethodGet, base+"/specs")

	if _, err := DeleteApiVersionSpec("a1", "v1", "s1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 4, http.MethodDelete, base+"/specs/s1")

	if _, err := GetApiVersionsDefinitions("a1", "v1", "d1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 5, http.MethodGet, base+"/definitions/d1")
}

func TestUnitUpdateApiVersionSpec(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := UpdateApiVersionSpec("a1", "v1", "s1", "New", []byte("{}"), "application/json", ""); err != nil {
		t.Fatal(err)
	}
	r := expectReq(t, reqs, 0, http.MethodPatch, hubBasePath+"/apis/a1/versions/v1/specs/s1")
	expectQuery(t, r, "updateMask=display_name%2Ccontents%2CspecType")
	if _, err := UpdateApiVersionSpec("a1", "v1", "s1", "", []byte("{}"), "", "http://x"); err == nil {
		t.Error("expected error when contents and sourceURI both set")
	}
}

func TestUnitSpecMimeTypes(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	for _, mt := range []string{"yml", "json", "wsdl", "proto", "other"} {
		if _, err := CreateApiVersionsSpec("a1", "v1", "s1", "", []byte("x"), mt, "", "http://docs"); err != nil {
			t.Fatalf("%s: %v", mt, err)
		}
	}
	want := []string{"application/yaml", "application/json", "application/wsdl", "application/text", "application/text"}
	for i, w := range want {
		if !strings.Contains((*reqs)[i].body, `"mimeType":"`+w+`"`) {
			t.Errorf("request %d body = %s, want mimeType %s", i, (*reqs)[i].body, w)
		}
	}
}

func TestUnitLintApiVersionSpec(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := LintApiVersionSpec("a1", "v1", "s1"); err != nil {
		t.Fatal(err)
	}
	if len(*reqs) != 1 || (*reqs)[0].method != http.MethodPost {
		t.Fatalf("unexpected requests: %+v", *reqs)
	}
	if !strings.Contains((*reqs)[0].path, "specs/s1") || !strings.Contains((*reqs)[0].path, "lint") {
		t.Errorf("path = %s", (*reqs)[0].path)
	}
}

func TestUnitCreateDeployment(t *testing.T) {
	reqs := recordingServer(t, 200, `{"name":"d1"}`)
	_, err := CreateDeployment("d1", "Dep", "desc", "", "http://docs", "http://res",
		[]string{"http://ep"}, APIGEE, PRODUCTION, SLO99_9)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, hubBasePath+"/deployments")
	expectQuery(t, r, "deploymentId=d1")
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatalf("bad body %q: %v", r.body, err)
	}
	if m["displayName"] != "Dep" || m["description"] != "desc" || m["resourceUri"] != "http://res" {
		t.Errorf("body = %v", m)
	}
	for _, k := range []string{"deploymentType", "environment", "slo", "documentation", "endpoints"} {
		if _, ok := m[k]; !ok {
			t.Errorf("body missing %s: %s", k, r.body)
		}
	}
}

func TestUnitCreateDeploymentMinimal(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := CreateDeployment("", "", "", "", "", "", nil, "", "", ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, hubBasePath+"/deployments")
	if r.query != "" {
		t.Errorf("query = %q", r.query)
	}
}

func TestUnitDeploymentCRUD(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := hubBasePath + "/deployments"
	if _, err := GetDeployment("d1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 0, http.MethodGet, base+"/d1")
	if _, err := ListDeployments("f", 10, "tok"); err != nil {
		t.Fatal(err)
	}
	expectQuery(t, expectReq(t, reqs, 1, http.MethodGet, base), "filter=f", "pageSize=10", "pageToken=tok")
	if _, err := DeleteDeployment("d1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 2, http.MethodDelete, base+"/d1")
}

func TestUnitUpdateDeployment(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	_, err := UpdateDeployment("d1", "New", "desc", "http://docs", "http://res",
		[]string{"ep"}, OTHERS, STAGING, SLO99_5)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPatch, hubBasePath+"/deployments/d1")
	expectQuery(t, r, "updateMask=displayName%2Cdescription%2Cdocumentation%2Cresource_uri%2Cdeployment_type%2Cenvironment%2Cslo%2Cendpoints")
}

func TestUnitUpdateDeploymentEmptyMask(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := UpdateDeployment("d1", "", "", "", "", nil, "", "", ""); err == nil {
		t.Fatal("expected error for empty update mask")
	}
	if len(*reqs) != 0 {
		t.Errorf("expected no requests, got %d", len(*reqs))
	}
}

// externalAPIServer serves an attribute lookup on GET and records everything else.
func externalAPIServer(t *testing.T) *[]recorded {
	t.Helper()
	reqs := &[]recorded{}
	clienttest.SetupMockClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*reqs = append(*reqs, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/attributes/") {
			_, _ = w.Write([]byte(`{"name":"attr","allowedValues":[{"id":"rest","displayName":"REST","immutable":false}]}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	return reqs
}

func TestUnitCreateExternalAPI(t *testing.T) {
	reqs := externalAPIServer(t)
	_, err := CreateExternalAPI("e1", "Ext", "desc", []string{"ep"}, []string{"/p"}, "http://docs", "api-type", "rest")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(*reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(*reqs))
	}
	expectReq(t, reqs, 0, http.MethodGet, hubBasePath+"/attributes/api-type")
	r := expectReq(t, reqs, 1, http.MethodPost, hubBasePath+"/externalApis")
	expectQuery(t, r, "externalApiId=e1")
	for _, want := range []string{`"displayName":"Ext"`, `"paths":["/p"]`, `"endpoints":["ep"]`, `"id":"rest"`} {
		if !strings.Contains(r.body, want) {
			t.Errorf("body missing %s: %s", want, r.body)
		}
	}
}

func TestUnitCreateExternalAPIUnknownAllowedValue(t *testing.T) {
	reqs := externalAPIServer(t)
	if _, err := CreateExternalAPI("e1", "Ext", "", nil, nil, "", "api-type", "missing"); err == nil {
		t.Fatal("expected allowedValue not found error")
	}
	if len(*reqs) != 1 {
		t.Errorf("got %d requests, want only the attribute lookup", len(*reqs))
	}
}

func TestUnitCreateExternalAPIAttributeError(t *testing.T) {
	recordingServer(t, 404, `{"error":{"code":404}}`)
	if _, err := CreateExternalAPI("e1", "Ext", "", nil, nil, "", "api-type", "rest"); err == nil {
		t.Fatal("expected error")
	}
}

func TestUnitExternalAPICRUD(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := hubBasePath + "/externalApis"
	if _, err := GetExternalAPI("e1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 0, http.MethodGet, base+"/e1")
	if _, err := ListExternalAPIs("", -1, ""); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 1, http.MethodGet, base)
	if _, err := DeleteExternalAPI("e1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 2, http.MethodDelete, base+"/e1")
}

func TestUnitUpdateExternalAPI(t *testing.T) {
	reqs := externalAPIServer(t)
	_, err := UpdateExternalAPI("e1", "New", "desc", []string{"ep"}, []string{"/p"}, "http://docs", "api-type", "rest")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 1, http.MethodPatch, hubBasePath+"/externalApis/e1")
	expectQuery(t, r, "updateMask=displayName%2Cdescription%2Cdocumentation%2Cpaths%2Cendpoints")
}

func TestUnitUpdateExternalAPIEmptyMask(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := UpdateExternalAPI("e1", "", "", nil, nil, "", "", ""); err == nil {
		t.Fatal("expected error")
	}
	if len(*reqs) != 0 {
		t.Errorf("expected no requests, got %d", len(*reqs))
	}
}

func TestUnitCreateAttribute(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	values := []byte(`[{"id":"a","displayName":"A","description":"d","immutable":true}]`)
	if _, err := CreateAttribute("attr1", "Attr", "desc", "API", "ENUM", values, 1); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, hubBasePath+"/attributes")
	expectQuery(t, r, "attributeId=attr1")
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatal(err)
	}
	if m["displayName"] != "Attr" || m["scope"] != "API" || m["dataType"] != "ENUM" {
		t.Errorf("body = %v", m)
	}
	if av, ok := m["allowedValues"].([]interface{}); !ok || len(av) != 1 {
		t.Errorf("allowedValues = %v", m["allowedValues"])
	}
}

func TestUnitCreateAttributeBadValues(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := CreateAttribute("attr1", "Attr", "", "API", "ENUM", []byte("nope"), 1); err == nil {
		t.Fatal("expected JSON error")
	}
	if len(*reqs) != 0 {
		t.Errorf("expected no requests, got %d", len(*reqs))
	}
}

func TestUnitAttributeCRUD(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := hubBasePath + "/attributes"
	if _, err := GetAttribute("attr1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 0, http.MethodGet, base+"/attr1")
	if _, err := ListAttributes("f", 3, ""); err != nil {
		t.Fatal(err)
	}
	expectQuery(t, expectReq(t, reqs, 1, http.MethodGet, base), "filter=f", "pageSize=3")
	if _, err := DeleteAttribute("attr1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 2, http.MethodDelete, base+"/attr1")
}

func TestUnitUpdateAttribute(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := UpdateAttribute("attr1", "displayName,description", "New", "desc", "", "", nil, 1); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPatch, hubBasePath+"/attributes/attr1")
	expectQuery(t, r, "updateMask=displayName%2Cdescription")
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatal(err)
	}
	if m["displayName"] != "New" || m["description"] != "desc" {
		t.Errorf("body = %v", m)
	}
	if _, ok := m["cardinality"]; ok {
		t.Error("cardinality 1 should be omitted")
	}
}

func TestUnitUpdateAttributeAllFields(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	_, err := UpdateAttribute("attr1", "scope", "N", "D", "VERSION", "STRING",
		[]byte(`[{"id":"x","displayName":"X"}]`), 5)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	b := (*reqs)[0].body
	for _, want := range []string{`"scope":"VERSION"`, `"dataType":"STRING"`, `"cardinality":5`, `"allowedValues"`} {
		if !strings.Contains(b, want) {
			t.Errorf("body missing %s: %s", want, b)
		}
	}
	if _, err := UpdateAttribute("attr1", "x", "", "", "", "", []byte("nope"), 1); err == nil {
		t.Error("expected JSON error")
	}
}

func TestUnitDependencyCRUD(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := hubBasePath + "/dependencies"
	if _, err := CreateDependency("dep1", "desc", "Consumer", "op/res", "", "Supplier", "", "ext/res"); err != nil {
		t.Fatalf("error: %v", err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, base)
	expectQuery(t, r, "dependencyId=dep1")
	for _, want := range []string{`"operationResourceName":"op/res"`, `"externalApiResourceName":"ext/res"`} {
		if !strings.Contains(r.body, want) {
			t.Errorf("body missing %s: %s", want, r.body)
		}
	}
	if _, err := GetDependency("dep1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 1, http.MethodGet, base+"/dep1")
	if _, err := ListDependencies("", -1, ""); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 2, http.MethodGet, base)
	if _, err := DeleteDependency("dep1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 3, http.MethodDelete, base+"/dep1")
}

func TestUnitCreateDependencyConflicts(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	if _, err := CreateDependency("d", "", "C", "op", "ext", "S", "", ""); err == nil {
		t.Error("expected consumer conflict error")
	}
	if _, err := CreateDependency("d", "", "C", "", "", "S", "op", "ext"); err == nil {
		t.Error("expected supplier conflict error")
	}
	if len(*reqs) != 0 {
		t.Errorf("expected no requests, got %d", len(*reqs))
	}
}

func TestUnitInstanceAndProjects(t *testing.T) {
	reqs := recordingServer(t, 200, `{}`)
	base := hubBasePath

	if _, err := CreateInstance("inst1", "cmek-key"); err != nil {
		t.Fatal(err)
	}
	r := expectReq(t, reqs, 0, http.MethodPost, base+"/apiHubInstances")
	expectQuery(t, r, "apiHubInstanceId=inst1")
	if !strings.Contains(r.body, "cmek-key") || !strings.Contains(r.body, "projects/test-project/locations/") {
		t.Errorf("body = %s", r.body)
	}

	if _, err := GetInstance("inst1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 1, http.MethodGet, base+"/apiHubInstances/inst1")

	if _, err := LookupInstance(); err != nil {
		t.Fatal(err)
	}
	if len(*reqs) != 3 || !strings.Contains((*reqs)[2].path, "apiHubInstances") {
		t.Errorf("lookup request = %+v", *reqs)
	}

	if _, err := RegisterHostProject("reg1", "gcp-proj"); err != nil {
		t.Fatal(err)
	}
	r = expectReq(t, reqs, 3, http.MethodPost, base+"/hostProjectRegistrations")
	expectQuery(t, r, "hostProjectRegistrationId=reg1")
	if r.body != `{"gcpProject":"gcp-proj"}` {
		t.Errorf("body = %s", r.body)
	}

	if _, err := ListHostProjects("", -1, ""); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 4, http.MethodGet, base+"/hostProjectRegistrations")

	if _, err := CreateRuntimeProjectAttachment("att1", "rt-proj"); err != nil {
		t.Fatal(err)
	}
	r = expectReq(t, reqs, 5, http.MethodPost, base+"/runtimeProjectAttachments")
	expectQuery(t, r, "runtimeProjectAttachmentId=att1")

	if _, err := GetRuntimeProjectAttachment("att1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 6, http.MethodGet, base+"/runtimeProjectAttachments/att1")

	if _, err := ListRuntimeProjectAttachments("", -1, ""); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 7, http.MethodGet, base+"/runtimeProjectAttachments")

	if _, err := DeleteRuntimeProjectAttachment("att1"); err != nil {
		t.Fatal(err)
	}
	expectReq(t, reqs, 8, http.MethodDelete, base+"/runtimeProjectAttachments/att1")
}
