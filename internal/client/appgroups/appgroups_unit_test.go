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

package appgroups

import (
	"encoding/json"
	"internal/client/clienttest"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	agBasePath  = "/v1/organizations/test-org/appgroups"
	agAppPath   = agBasePath + "/grp/apps"
	agKeysPath  = agAppPath + "/app1/keys"
	agErrorBody = `{"error":{"code":500,"message":"boom"}}`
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

// errorServer fails every request with a 500.
func errorServer(t *testing.T) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(agErrorBody))
	})
	clienttest.SetupMockClient(t, mux)
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// ---- appgroups.go ----

func TestUnitCreateAppGroup(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		body := readJSONBody(t, r)
		if body["name"] != "grp" || body["channelUri"] != "https://example.com" ||
			body["channelId"] != "ch1" || body["displayName"] != "Group" {
			t.Errorf("unexpected body: %v", body)
		}
		attrs, _ := body["attributes"].([]any)
		if len(attrs) != 2 {
			t.Errorf("attributes = %v, want 2 entries (custom + developer details)", attrs)
		}
		_, _ = w.Write([]byte(`{"name":"grp"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Create("grp", "https://example.com", "ch1", "Group",
		map[string]string{"k": "v"}, map[string]string{"dev1": "admin"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if !strings.Contains(string(resp), "grp") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitCreateAppGroupMinimal(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath, func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(t, r)
		if len(body) != 1 || body["name"] != "grp" {
			t.Errorf("unexpected body: %v", body)
		}
		_, _ = w.Write([]byte(`{"name":"grp"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Create("grp", "", "", "", nil, nil); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
}

func TestUnitCreateAppGroupError(t *testing.T) {
	errorServer(t)
	if _, err := Create("grp", "", "", "", nil, nil); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitGetAppGroup(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != agBasePath+"/grp" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"grp"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Get("grp")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(string(resp), "grp") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetAppGroupNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Get("missing"); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitDeleteAppGroup(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != agBasePath+"/grp" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"grp"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Delete("grp"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
}

func TestUnitDeleteAppGroupError(t *testing.T) {
	errorServer(t)
	if _, err := Delete("grp"); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitUpdateAppGroup(t *testing.T) {
	var putBody map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != agBasePath+"/grp" {
			t.Errorf("path = %s", r.URL.Path)
		}
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"name":"grp","displayName":"Old","channelId":"oldch","attributes":[{"name":"old","value":"x"}]}`))
		case http.MethodPut:
			putBody = readJSONBody(t, r)
			_, _ = w.Write([]byte(`{"name":"grp"}`))
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	})
	clienttest.SetupMockClient(t, mux)

	_, err := Update("grp", "https://new.example.com", "newch", "New",
		map[string]string{"k": "v"}, map[string]string{"dev1": "admin"})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if putBody["displayName"] != "New" || putBody["channelId"] != "newch" ||
		putBody["channelUri"] != "https://new.example.com" {
		t.Errorf("unexpected PUT body: %v", putBody)
	}
	attrs, _ := putBody["attributes"].([]any)
	if len(attrs) != 2 {
		t.Fatalf("attributes = %v, want custom + developer details (old attrs cleared)", attrs)
	}
	for _, a := range attrs {
		if a.(map[string]any)["name"] == "old" {
			t.Errorf("old attribute was not cleared: %v", attrs)
		}
	}
}

func TestUnitUpdateAppGroupKeepsFields(t *testing.T) {
	var putBody map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"name":"grp","displayName":"Old","channelId":"oldch"}`))
			return
		}
		putBody = readJSONBody(t, r)
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Update("grp", "", "", "", nil, nil); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if putBody["displayName"] != "Old" || putBody["channelId"] != "oldch" {
		t.Errorf("existing fields not preserved: %v", putBody)
	}
	if _, ok := putBody["attributes"]; ok {
		t.Errorf("attributes should be absent: %v", putBody)
	}
}

func TestUnitUpdateAppGroupGetFails(t *testing.T) {
	errorServer(t)
	if _, err := Update("grp", "", "", "", nil, nil); err == nil {
		t.Fatal("expected error when Get fails")
	}
}

func TestUnitUpdateAppGroupBadJSON(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Update("grp", "", "", "", nil, nil); err == nil {
		t.Fatal("expected unmarshal error")
	}
}

func TestUnitManageAppGroup(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if got := r.URL.Query().Get("action"); got != "active" {
			t.Errorf("action = %q", got)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/octet-stream" {
			t.Errorf("content-type = %q", ct)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := Manage("grp", "active"); err != nil {
		t.Fatalf("Manage returned error: %v", err)
	}
}

func TestUnitManageAppGroupInvalidAction(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if _, err := Manage("grp", "bogus"); err == nil {
		t.Fatal("expected error for invalid action")
	}
}

func TestUnitListAppGroups(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("pageSize") != "10" || q.Get("pageToken") != "tok" || q.Get("filter") != `name="a"` {
			t.Errorf("query = %v", q)
		}
		_, _ = w.Write([]byte(`{"appGroups":[{"name":"a"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(10, "tok", `name="a"`); err != nil {
		t.Fatalf("List returned error: %v", err)
	}
}

func TestUnitListAppGroupsNoParams(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := List(-1, "", ""); err != nil {
		t.Fatalf("List returned error: %v", err)
	}
}

func TestUnitListAppGroupsError(t *testing.T) {
	errorServer(t)
	if _, err := List(-1, "", ""); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitExportAppGroupsPaginates(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("pageToken") == "" {
			_, _ = w.Write([]byte(`{"appGroups":[{"name":"a"}],"nextPageToken":"p2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"appGroups":[{"name":"b"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := Export()
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}
	var out []appgroup
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if calls != 2 || len(out) != 2 || out[0].Name != "a" || out[1].Name != "b" {
		t.Errorf("calls=%d out=%v", calls, out)
	}
}

func TestUnitExportAppGroupsErrors(t *testing.T) {
	errorServer(t)
	if _, err := Export(); err == nil {
		t.Fatal("expected error on 500")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})
	clienttest.SetupMockClient(t, mux)
	if _, err := Export(); err == nil {
		t.Fatal("expected unmarshal error")
	}
}

func TestUnitImportAppGroups(t *testing.T) {
	var created, updated []string
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"appGroups":[{"name":"existing"}]}`))
		case http.MethodPost:
			body := readJSONBody(t, r)
			created = append(created, body["name"].(string))
			_, _ = w.Write([]byte(`{}`))
		}
	})
	mux.HandleFunc(agBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"name":"existing"}`))
			return
		}
		updated = append(updated, r.URL.Path)
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeFile(t, "ag.json", `[{"name":"existing","displayName":"E"},{"name":"fresh","attributes":[{"name":"a","value":"b"}]}]`)
	if err := Import(1, f); err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if len(created) != 1 || created[0] != "fresh" {
		t.Errorf("created = %v", created)
	}
	if len(updated) != 1 || updated[0] != agBasePath+"/existing" {
		t.Errorf("updated = %v", updated)
	}
}

func TestUnitImportAppGroupsErrors(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if err := Import(1, filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("expected error for missing file")
	}

	errorServer(t)
	f := writeFile(t, "ag.json", `[{"name":"x"}]`)
	if err := Import(1, f); err == nil {
		t.Error("expected error when export fails")
	}
}

func TestUnitImportAppGroupsCreateFails(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusConflict)
	})
	clienttest.SetupMockClient(t, mux)

	f := writeFile(t, "ag.json", `[{"name":"x"}]`)
	if err := Import(2, f); err == nil {
		t.Fatal("expected aggregated create error")
	}
}

func TestUnitReadAppGroupsFile(t *testing.T) {
	got, err := readAppGroupsFile(writeFile(t, "a.json", `[{"name":"a"},{"name":"b"}]`))
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, err %v", got, err)
	}
	if _, err := readAppGroupsFile(writeFile(t, "bad.json", `{`)); err == nil {
		t.Error("expected error for invalid JSON")
	}
	if _, err := readAppGroupsFile(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("expected error for missing file")
	}
}

func TestUnitGetMapAttributes(t *testing.T) {
	got := getMapAttributes([]attribute{{Name: "a", Value: "1"}, {Name: "b", Value: "2"}})
	if len(got) != 2 || got["a"] != "1" || got["b"] != "2" {
		t.Errorf("got %v", got)
	}
	if got := getMapAttributes(nil); len(got) != 0 {
		t.Errorf("got %v, want empty", got)
	}
}

func TestUnitGetDeveloperDetails(t *testing.T) {
	s := getDeveloperDetails(map[string]string{"dev1": "admin"})
	var out []devDetail
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("not valid JSON %q: %v", s, err)
	}
	if len(out) != 1 || out[0].DeveloperId != "dev1" || len(out[0].Roles) != 1 || out[0].Roles[0] != "admin" {
		t.Errorf("got %+v", out)
	}
	if got := getDeveloperDetails(nil); got != "[]" {
		t.Errorf("got %q, want []", got)
	}
}

func TestUnitConvertToAttributes(t *testing.T) {
	got := convertToAttributes(map[string]string{"a": "1", "b": "2"})
	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	m := getMapAttributes(got)
	if m["a"] != "1" || m["b"] != "2" {
		t.Errorf("round trip mismatch: %v", m)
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

// ---- app.go ----

func TestUnitCreateApp(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agAppPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		body := readJSONBody(t, r)
		if body["name"] != "app1" || body["callbackUrl"] != "https://cb" || body["keyExpiresIn"] != "3600" {
			t.Errorf("unexpected body: %v", body)
		}
		if prods, _ := body["apiProducts"].([]any); len(prods) != 2 {
			t.Errorf("apiProducts = %v", body["apiProducts"])
		}
		if scopes, _ := body["scopes"].([]any); len(scopes) != 1 {
			t.Errorf("scopes = %v", body["scopes"])
		}
		if attrs, _ := body["attributes"].([]any); len(attrs) != 1 {
			t.Errorf("attributes = %v", body["attributes"])
		}
		_, _ = w.Write([]byte(`{"name":"app1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := CreateApp("grp", "app1", "3600", "https://cb", []string{"p1", "p2"},
		[]string{"read"}, map[string]string{"k": "v"}); err != nil {
		t.Fatalf("CreateApp returned error: %v", err)
	}
}

func TestUnitCreateAppMinimal(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agAppPath, func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(t, r)
		if len(body) != 1 || body["name"] != "app1" {
			t.Errorf("unexpected body: %v", body)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := CreateApp("grp", "app1", "", "", nil, nil, nil); err != nil {
		t.Fatalf("CreateApp returned error: %v", err)
	}
}

func TestUnitCreateAppError(t *testing.T) {
	errorServer(t)
	if _, err := CreateApp("grp", "app1", "", "", nil, nil, nil); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitUpdateApp(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agAppPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.URL.Path != agAppPath+"/app1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := UpdateApp("grp", "app1", "", "https://cb", nil, nil, nil); err != nil {
		t.Fatalf("UpdateApp returned error: %v", err)
	}
}

func TestUnitGetApp(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agAppPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != agAppPath+"/app1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"app1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := GetApp("grp", "app1")
	if err != nil {
		t.Fatalf("GetApp returned error: %v", err)
	}
	if !strings.Contains(string(resp), "app1") {
		t.Errorf("unexpected response: %s", resp)
	}
}

func TestUnitGetAppNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetApp("grp", "missing"); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestUnitDeleteApp(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agAppPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != agAppPath+"/app1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := DeleteApp("grp", "app1"); err != nil {
		t.Fatalf("DeleteApp returned error: %v", err)
	}
}

func TestUnitListApps(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agAppPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("pageSize") != "5" || q.Get("pageToken") != "tok" {
			t.Errorf("query = %v", q)
		}
		_, _ = w.Write([]byte(`{"appGroupApps":[{"name":"app1"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ListApps("grp", 5, "tok"); err != nil {
		t.Fatalf("ListApps returned error: %v", err)
	}
}

func TestUnitListAppsNoParams(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agAppPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ListApps("grp", -1, ""); err != nil {
		t.Fatalf("ListApps returned error: %v", err)
	}
}

func TestUnitManageApp(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agAppPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Query().Get("action") != "revoke" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ManageApp("grp", "app1", "revoke"); err != nil {
		t.Fatalf("ManageApp returned error: %v", err)
	}
	if _, err := ManageApp("grp", "app1", "bogus"); err == nil {
		t.Error("expected error for invalid action")
	}
}

func TestUnitExportApps(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc(agAppPath, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("pageToken") == "" {
			_, _ = w.Write([]byte(`{"appGroupApps":[{"name":"a1"}],"nextPageToken":"p2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"appGroupApps":[{"name":"a2"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	resp, err := ExportApps("grp")
	if err != nil {
		t.Fatalf("ExportApps returned error: %v", err)
	}
	var out []appgroupapp
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if calls != 2 || len(out) != 2 {
		t.Errorf("calls=%d out=%v", calls, out)
	}
}

func TestUnitExportAppsErrors(t *testing.T) {
	errorServer(t)
	if _, err := ExportApps("grp"); err == nil {
		t.Fatal("expected error on 500")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})
	clienttest.SetupMockClient(t, mux)
	if _, err := ExportApps("grp"); err == nil {
		t.Fatal("expected unmarshal error")
	}
}

func TestUnitImportAppsFileErrors(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if err := ImportApps(1, filepath.Join(t.TempDir(), "missing.json"), "grp"); err == nil {
		t.Error("expected error for missing file")
	}
	if err := ImportApps(1, writeFile(t, "bad.json", `{`), "grp"); err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestUnitReadAppsFile(t *testing.T) {
	got, err := readAppsFile(writeFile(t, "a.json", `[{"name":"a"},{"name":"b"}]`))
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, err %v", got, err)
	}
	if _, err := readAppsFile(writeFile(t, "bad.json", `{`)); err == nil {
		t.Error("expected error for invalid JSON")
	}
	if _, err := readAppsFile(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("expected error for missing file")
	}
}

func TestUnitGetAPIProductsAsArray(t *testing.T) {
	got := getAPIProductsAsArray([]apiProduct{{ApiProduct: "p1"}, {ApiProduct: "p2"}})
	if len(got) != 2 || got[0] != "p1" || got[1] != "p2" {
		t.Errorf("got %v", got)
	}
	if got := getAPIProductsAsArray(nil); len(got) != 0 {
		t.Errorf("got %v, want empty", got)
	}
}

// ---- keys.go ----

func TestUnitCreateKey(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agKeysPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		body := readJSONBody(t, r)
		if body["consumerKey"] != "ck" || body["consumerSecret"] != "cs" || body["expiresInSeconds"] != "60" {
			t.Errorf("unexpected body: %v", body)
		}
		if attrs, _ := body["attributes"].([]any); len(attrs) != 1 {
			t.Errorf("attributes = %v", body["attributes"])
		}
		_, _ = w.Write([]byte(`{"consumerKey":"ck"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := CreateKey("grp", "app1", "ck", "cs", "60", nil, []string{"s1"}, map[string]string{"k": "v"}); err != nil {
		t.Fatalf("CreateKey returned error: %v", err)
	}
}

func TestUnitCreateKeyWithProducts(t *testing.T) {
	var methods []string
	mux := http.NewServeMux()
	mux.HandleFunc(agKeysPath, func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, "create")
		_, _ = w.Write([]byte(`{"consumerKey":"ck"}`))
	})
	mux.HandleFunc(agKeysPath+"/ck", func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, "update")
		body := readJSONBody(t, r)
		if prods, _ := body["apiProducts"].([]any); len(prods) != 2 {
			t.Errorf("apiProducts = %v", body["apiProducts"])
		}
		_, _ = w.Write([]byte(`{"consumerKey":"ck"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := CreateKey("grp", "app1", "ck", "cs", "", []string{"p1", "p2"}, nil, nil); err != nil {
		t.Fatalf("CreateKey returned error: %v", err)
	}
	if strings.Join(methods, ",") != "create,update" {
		t.Errorf("call order = %v", methods)
	}
}

func TestUnitCreateKeyError(t *testing.T) {
	errorServer(t)
	if _, err := CreateKey("grp", "app1", "", "", "", nil, nil, nil); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestUnitGetKey(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agKeysPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != agKeysPath+"/ck" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"consumerKey":"ck"}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := GetKey("grp", "app1", "ck"); err != nil {
		t.Fatalf("GetKey returned error: %v", err)
	}
}

func TestUnitDeleteKey(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agKeysPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != agKeysPath+"/ck" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := DeleteKey("grp", "app1", "ck"); err != nil {
		t.Fatalf("DeleteKey returned error: %v", err)
	}
}

func TestUnitManageKey(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agKeysPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Query().Get("action") != "approve" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := ManageKey("grp", "app1", "ck", "approve"); err != nil {
		t.Fatalf("ManageKey returned error: %v", err)
	}
	if _, err := ManageKey("grp", "app1", "ck", "bogus"); err == nil {
		t.Error("expected error for invalid action")
	}
}

func TestUnitUpdateKeyProducts(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agKeysPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != agKeysPath+"/ck" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body := readJSONBody(t, r)
		if prods, _ := body["apiProducts"].([]any); len(prods) != 1 || prods[0] != "p1" {
			t.Errorf("apiProducts = %v", body["apiProducts"])
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := UpdateKeyProducts("grp", "app1", "ck", []string{"p1"}); err != nil {
		t.Fatalf("UpdateKeyProducts returned error: %v", err)
	}
}

func TestUnitDeleteKeyProduct(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agKeysPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != agKeysPath+"/ck/apiproducts/p1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if _, err := DeleteKeyProduct("grp", "app1", "ck", "p1"); err != nil {
		t.Fatalf("DeleteKeyProduct returned error: %v", err)
	}
}

func TestUnitDeleteKeyProductError(t *testing.T) {
	errorServer(t)
	if _, err := DeleteKeyProduct("grp", "app1", "ck", "p1"); err == nil {
		t.Fatal("expected error on 500")
	}
}

// ---- app.go: key-less create, bulk import/export ----

const (
	agNewAppPath  = agBasePath + "/grp/apps"
	agNewKeysPath = agNewAppPath + "/newapp/keys"
)

func TestUnitCreateAppNoKey(t *testing.T) {
	deleted := ""
	mux := http.NewServeMux()
	mux.HandleFunc(agNewAppPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"name":"newapp","credentials":[{"consumerKey":"autokey"}]}`))
	})
	mux.HandleFunc(agNewKeysPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deleted = r.URL.Path
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	if err := createAppNoKey("grp", "newapp", "-1", "", nil, nil, nil); err != nil {
		t.Fatalf("createAppNoKey returned error: %v", err)
	}
	if deleted != agNewKeysPath+"/autokey" {
		t.Errorf("deleted = %q, want auto-generated key removed", deleted)
	}
}

func TestUnitCreateAppNoKeyErrors(t *testing.T) {
	errorServer(t)
	if err := createAppNoKey("grp", "newapp", "-1", "", nil, nil, nil); err == nil {
		t.Error("expected error when create fails")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})
	clienttest.SetupMockClient(t, mux)
	if err := createAppNoKey("grp", "newapp", "-1", "", nil, nil, nil); err == nil {
		t.Error("expected unmarshal error")
	}
}

func TestUnitImportApps(t *testing.T) {
	var mu sync.Mutex
	var created, keyed []string
	mux := http.NewServeMux()
	mux.HandleFunc(agNewAppPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"appGroupApps":[{"name":"existing"}]}`))
			return
		}
		body := readJSONBody(t, r)
		mu.Lock()
		created = append(created, body["name"].(string))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"name":"newapp","credentials":[{"consumerKey":"autokey"}]}`))
	})
	mux.HandleFunc(agNewAppPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == agNewKeysPath {
			body := readJSONBody(t, r)
			mu.Lock()
			keyed = append(keyed, body["consumerKey"].(string))
			mu.Unlock()
		}
		_, _ = w.Write([]byte(`{"consumerKey":"k1"}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeFile(t, "apps.json", `[
		{"name":"existing"},
		{"name":"newapp","credentials":[{"consumerKey":"k1","consumerSecret":"s1"}]}
	]`)
	if err := ImportApps(1, f, "grp"); err != nil {
		t.Fatalf("ImportApps returned error: %v", err)
	}
	if len(created) != 1 || created[0] != "newapp" {
		t.Errorf("created = %v", created)
	}
	if len(keyed) != 1 || keyed[0] != "k1" {
		t.Errorf("keyed = %v", keyed)
	}
}

func TestUnitImportAppsErrors(t *testing.T) {
	// Export of existing apps fails.
	errorServer(t)
	f := writeFile(t, "apps.json", `[{"name":"newapp"}]`)
	if err := ImportApps(1, f, "grp"); err == nil {
		t.Error("expected error when export fails")
	}

	// Export OK, create fails.
	mux := http.NewServeMux()
	mux.HandleFunc(agNewAppPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusConflict)
	})
	clienttest.SetupMockClient(t, mux)
	if err := ImportApps(2, f, "grp"); err == nil {
		t.Error("expected aggregated create error")
	}
}

func TestUnitImportAppsKeyCreateFails(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agNewAppPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write([]byte(`{"credentials":[{"consumerKey":"autokey"}]}`))
	})
	mux.HandleFunc(agNewKeysPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	mux.HandleFunc(agNewKeysPath+"/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeFile(t, "apps.json", `[{"name":"newapp","credentials":[{"consumerKey":"k1","consumerSecret":"s1"}]}]`)
	if err := ImportApps(1, f, "grp"); err == nil {
		t.Fatal("expected error when key create fails")
	}
}

func TestUnitImportAppsSkipsExisting(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agNewAppPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"appGroupApps":[{"name":"existing"}]}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeFile(t, "apps.json", `[{"name":"existing"}]`)
	// Existing app is skipped, so no create calls occur and import succeeds.
	if err := ImportApps(1, f, "grp"); err != nil {
		t.Fatalf("ImportApps returned error: %v", err)
	}
}

func TestUnitExportAllApps(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agBasePath+"/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case agBasePath + "/g1/apps":
			_, _ = w.Write([]byte(`{"appGroupApps":[{"name":"a1","appGroup":"g1"}]}`))
		case agBasePath + "/g2/apps":
			_, _ = w.Write([]byte(`{"appGroupApps":[{"name":"a2","appGroup":"g2"}]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	clienttest.SetupMockClient(t, mux)

	results, err := ExportAllApps([]byte(`[{"name":"g1"},{"name":"g2"}]`), 2)
	if err != nil {
		t.Fatalf("ExportAllApps returned error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	joined := string(results[0]) + string(results[1])
	if !strings.Contains(joined, "a1") || !strings.Contains(joined, "a2") {
		t.Errorf("results missing apps: %s", joined)
	}
}

func TestUnitExportAllAppsErrors(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if _, err := ExportAllApps([]byte(`not json`), 1); err == nil {
		t.Error("expected unmarshal error")
	}

	errorServer(t)
	if _, err := ExportAllApps([]byte(`[{"name":"g1"}]`), 1); err == nil {
		t.Error("expected error when export fails")
	}
}

func TestUnitExportAllAppsEmpty(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	results, err := ExportAllApps([]byte(`[]`), 1)
	if err != nil {
		t.Fatalf("ExportAllApps returned error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("results = %v, want empty", results)
	}
}

func TestUnitImportAllApps(t *testing.T) {
	var mu sync.Mutex
	var created, keyed []string
	mux := http.NewServeMux()
	mux.HandleFunc(agNewAppPath, func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(t, r)
		mu.Lock()
		created = append(created, body["name"].(string))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"name":"newapp","credentials":[{"consumerKey":"autokey"}]}`))
	})
	mux.HandleFunc(agNewAppPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == agNewKeysPath {
			body := readJSONBody(t, r)
			mu.Lock()
			keyed = append(keyed, body["consumerKey"].(string))
			mu.Unlock()
		}
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeFile(t, "all.json", `[[{"name":"newapp","appGroup":"grp","credentials":[{"consumerKey":"k1","consumerSecret":"s1"}]}]]`)
	if err := ImportAllApps(1, f); err != nil {
		t.Fatalf("ImportAllApps returned error: %v", err)
	}
	if len(created) != 1 || created[0] != "newapp" {
		t.Errorf("created = %v", created)
	}
	if len(keyed) != 1 || keyed[0] != "k1" {
		t.Errorf("keyed = %v", keyed)
	}
}

func TestUnitImportAllAppsErrors(t *testing.T) {
	clienttest.SetupMockClient(t, http.NewServeMux())
	if err := ImportAllApps(1, filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("expected error for missing file")
	}
	if err := ImportAllApps(1, writeFile(t, "bad.json", `{`)); err == nil {
		t.Error("expected error for invalid JSON")
	}

	errorServer(t)
	f := writeFile(t, "all.json", `[[{"name":"newapp","appGroup":"grp"}]]`)
	if err := ImportAllApps(2, f); err == nil {
		t.Error("expected aggregated create error")
	}
}

func TestUnitImportAllAppsKeyCreateFails(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(agNewAppPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"credentials":[{"consumerKey":"autokey"}]}`))
	})
	mux.HandleFunc(agNewKeysPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	mux.HandleFunc(agNewKeysPath+"/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	clienttest.SetupMockClient(t, mux)

	f := writeFile(t, "all.json", `[[{"name":"newapp","appGroup":"grp","credentials":[{"consumerKey":"k1","consumerSecret":"s1"}]}]]`)
	if err := ImportAllApps(1, f); err == nil {
		t.Fatal("expected error when key create fails")
	}
}

func TestUnitReadAppsArrayFile(t *testing.T) {
	got, err := readAppsArrayFile(writeFile(t, "a.json", `[[{"name":"a"}],[{"name":"b"}]]`))
	if err != nil || len(got) != 2 || got[1][0].Name != "b" {
		t.Fatalf("got %v, err %v", got, err)
	}
	if _, err := readAppsArrayFile(writeFile(t, "bad.json", `{`)); err == nil {
		t.Error("expected error for invalid JSON")
	}
	if _, err := readAppsArrayFile(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("expected error for missing file")
	}
}
