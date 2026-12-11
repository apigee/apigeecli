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

package proxybundle

import (
	"archive/zip"
	"internal/bundlegen"
	"internal/bundlegen/apiproxydef"
	"internal/clilog"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// chdir changes into dir for the duration of the test (t.Chdir needs go1.24).
func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

// unitSetup initializes logging (archiveBundle logs) and moves into a fresh
// temp directory because the generators write <name>.zip into the working dir.
func unitSetup(t *testing.T) string {
	t.Helper()
	clilog.Init(false, false, true, true)
	dir := t.TempDir()
	chdir(t, dir)
	return dir
}

func zipEntries(t *testing.T, zipPath string) map[string]string {
	t.Helper()
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip %s: %v", zipPath, err)
	}
	defer r.Close()
	out := map[string]string{}
	for _, f := range r.File {
		if strings.HasSuffix(f.Name, "/") {
			out[f.Name] = ""
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open entry %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read entry %s: %v", f.Name, err)
		}
		out[f.Name] = string(b)
	}
	return out
}

func entryNames(m map[string]string) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func assertEntry(t *testing.T, entries map[string]string, name string) {
	t.Helper()
	if _, ok := entries[name]; !ok {
		t.Errorf("zip is missing %q; entries: %v", name, entryNames(entries))
	}
}

func assertNoEntry(t *testing.T, entries map[string]string, name string) {
	t.Helper()
	if _, ok := entries[name]; ok {
		t.Errorf("zip should not contain %q; entries: %v", name, entryNames(entries))
	}
}

func TestUnitWriteXMLData(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.xml")
	if err := writeXMLData(p, "<a/>"); err != nil {
		t.Fatalf("writeXMLData returned error: %v", err)
	}
	got, err := os.ReadFile(p)
	if err != nil || string(got) != "<a/>" {
		t.Errorf("content = %q, err %v", got, err)
	}
	// overwrite truncates
	if err := writeXMLData(p, "<b/>"); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(p)
	if string(got) != "<b/>" {
		t.Errorf("content after overwrite = %q", got)
	}
}

func TestUnitWriteXMLDataBadPath(t *testing.T) {
	if err := writeXMLData(filepath.Join(t.TempDir(), "missing", "a.xml"), "x"); err == nil {
		t.Fatal("expected error for nonexistent directory")
	}
}

func TestUnitGenerateAPIProxyBundleFromOAS(t *testing.T) {
	dir := unitSetup(t)
	apiproxydef.SetDisplayName("oas-proxy")

	err := GenerateAPIProxyBundleFromOAS("oas-proxy", "openapi: 3.0.0", "spec.yaml", false, true,
		bundlegen.TargetOptions{})
	if err != nil {
		t.Fatalf("GenerateAPIProxyBundleFromOAS returned error: %v", err)
	}
	entries := zipEntries(t, filepath.Join(dir, "oas-proxy.zip"))
	assertEntry(t, entries, "apiproxy/oas-proxy.xml")
	assertEntry(t, entries, "apiproxy/proxies/default.xml")
	assertEntry(t, entries, "apiproxy/targets/")
	assertEntry(t, entries, "apiproxy/resources/oas/spec.yaml")
	assertEntry(t, entries, "apiproxy/policies/OpenAPI-Spec-Validation-1.xml")
	assertEntry(t, entries, "apiproxy/policies/Add-CORS.xml")
	assertNoEntry(t, entries, "apiproxy/integration-endpoints/default.xml")
	if got := entries["apiproxy/resources/oas/spec.yaml"]; got != "openapi: 3.0.0" {
		t.Errorf("spec content = %q", got)
	}
	if got := entries["apiproxy/oas-proxy.xml"]; !strings.Contains(got, "<APIProxy") {
		t.Errorf("proxy descriptor = %q", got)
	}
	if got := entries["apiproxy/policies/OpenAPI-Spec-Validation-1.xml"]; !strings.Contains(got, "spec.yaml") {
		t.Errorf("validation policy does not reference spec: %q", got)
	}
}

func TestUnitGenerateAPIProxyBundleFromOASSkipPolicyNoCORS(t *testing.T) {
	dir := unitSetup(t)

	err := GenerateAPIProxyBundleFromOAS("skip", "openapi: 3.1.0", "spec.yaml", true, false,
		bundlegen.TargetOptions{})
	if err != nil {
		t.Fatalf("GenerateAPIProxyBundleFromOAS returned error: %v", err)
	}
	entries := zipEntries(t, filepath.Join(dir, "skip.zip"))
	assertEntry(t, entries, "apiproxy/skip.xml")
	assertNoEntry(t, entries, "apiproxy/resources/oas/spec.yaml")
	assertNoEntry(t, entries, "apiproxy/policies/OpenAPI-Spec-Validation-1.xml")
	assertNoEntry(t, entries, "apiproxy/policies/Add-CORS.xml")
}

func TestUnitGenerateAPIProxyBundleFromOASIntegration(t *testing.T) {
	dir := unitSetup(t)

	opts := bundlegen.TargetOptions{
		IntegrationBackend: bundlegen.IntegrationBackendOptions{
			IntegrationName: "my-integration",
			TriggerName:     "api_trigger/my-trigger",
		},
	}
	if err := GenerateAPIProxyBundleFromOAS("int-oas", "c", "spec.yaml", true, false, opts); err != nil {
		t.Fatalf("GenerateAPIProxyBundleFromOAS returned error: %v", err)
	}
	entries := zipEntries(t, filepath.Join(dir, "int-oas.zip"))
	assertEntry(t, entries, "apiproxy/integration-endpoints/default.xml")
	assertEntry(t, entries, "apiproxy/policies/set-integration-request.xml")
	assertNoEntry(t, entries, "apiproxy/targets/")
	if got := entries["apiproxy/policies/set-integration-request.xml"]; !strings.Contains(got, "my-integration") {
		t.Errorf("integration policy = %q", got)
	}
}

func TestUnitGenerateAPIProxyBundleFromGQL(t *testing.T) {
	dir := unitSetup(t)

	err := GenerateAPIProxyBundleFromGQL("gql-proxy", "type Query { a: Int }", "schema.graphql",
		"PARSE", "header", "x-api-key", false, true, "target.ref", "https://gql.example.com")
	if err != nil {
		t.Fatalf("GenerateAPIProxyBundleFromGQL returned error: %v", err)
	}
	entries := zipEntries(t, filepath.Join(dir, "gql-proxy.zip"))
	assertEntry(t, entries, "apiproxy/gql-proxy.xml")
	assertEntry(t, entries, "apiproxy/proxies/default.xml")
	assertEntry(t, entries, "apiproxy/resources/graphql/schema.graphql")
	assertEntry(t, entries, "apiproxy/policies/Set-Target-1.xml")
	assertEntry(t, entries, "apiproxy/policies/Validate-gql-proxy-Schema.xml")
	assertEntry(t, entries, "apiproxy/policies/Verify-API-Key-gql-proxy.xml")
	assertEntry(t, entries, "apiproxy/policies/Add-CORS.xml")
	if got := entries["apiproxy/policies/Verify-API-Key-gql-proxy.xml"]; !strings.Contains(got, "x-api-key") {
		t.Errorf("verify api key policy = %q", got)
	}
}

func TestUnitGenerateAPIProxyBundleFromGQLMinimal(t *testing.T) {
	dir := unitSetup(t)

	err := GenerateAPIProxyBundleFromGQL("gql-min", "s", "schema.graphql", "", "", "", true, false, "", "")
	if err != nil {
		t.Fatalf("GenerateAPIProxyBundleFromGQL returned error: %v", err)
	}
	entries := zipEntries(t, filepath.Join(dir, "gql-min.zip"))
	assertNoEntry(t, entries, "apiproxy/policies/Set-Target-1.xml")
	assertNoEntry(t, entries, "apiproxy/policies/Verify-API-Key-gql-min.xml")
	assertNoEntry(t, entries, "apiproxy/policies/Add-CORS.xml")
	assertNoEntry(t, entries, "apiproxy/resources/graphql/schema.graphql")
}

func TestUnitGenerateIntegrationAPIProxyBundle(t *testing.T) {
	dir := unitSetup(t)

	if err := GenerateIntegrationAPIProxyBundle("int-proxy", "my-integration", "api_trigger/t1", false); err != nil {
		t.Fatalf("GenerateIntegrationAPIProxyBundle returned error: %v", err)
	}
	entries := zipEntries(t, filepath.Join(dir, "int-proxy.zip"))
	assertEntry(t, entries, "apiproxy/int-proxy.xml")
	assertEntry(t, entries, "apiproxy/proxies/default.xml")
	assertEntry(t, entries, "apiproxy/integration-endpoints/default.xml")
	assertEntry(t, entries, "apiproxy/policies/set-integration-request.xml")
	pol := entries["apiproxy/policies/set-integration-request.xml"]
	if !strings.Contains(pol, "my-integration") || !strings.Contains(pol, "t1") {
		t.Errorf("integration policy = %q", pol)
	}
}

func TestUnitGenerateAPIProxyBundleFromSwagger(t *testing.T) {
	dir := unitSetup(t)

	if err := GenerateAPIProxyBundleFromSwagger("swagger-proxy", false, true); err != nil {
		t.Fatalf("GenerateAPIProxyBundleFromSwagger returned error: %v", err)
	}
	entries := zipEntries(t, filepath.Join(dir, "swagger-proxy.zip"))
	assertEntry(t, entries, "apiproxy/swagger-proxy.xml")
	assertEntry(t, entries, "apiproxy/proxies/default.xml")
	assertEntry(t, entries, "apiproxy/policies/Add-CORS.xml")
}

func TestUnitGenerateAPIProxyBundleFromSwaggerNoCORS(t *testing.T) {
	dir := unitSetup(t)

	if err := GenerateAPIProxyBundleFromSwagger("swagger-nocors", true, false); err != nil {
		t.Fatalf("GenerateAPIProxyBundleFromSwagger returned error: %v", err)
	}
	entries := zipEntries(t, filepath.Join(dir, "swagger-nocors.zip"))
	assertEntry(t, entries, "apiproxy/swagger-nocors.xml")
	assertNoEntry(t, entries, "apiproxy/policies/Add-CORS.xml")
}

func TestUnitGenerateArchiveBundle(t *testing.T) {
	dir := unitSetup(t)
	src := filepath.Join(dir, "src", "apiproxy")
	if err := os.MkdirAll(filepath.Join(src, "policies"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "p.xml"), []byte("<p/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "policies", "a.xml"), []byte("<a/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	// editor backup files are skipped
	if err := os.WriteFile(filepath.Join(src, "policies", "a.xml~"), []byte("backup"), 0o600); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "out.zip")
	if err := GenerateArchiveBundle(src, out, false); err != nil {
		t.Fatalf("GenerateArchiveBundle returned error: %v", err)
	}
	entries := zipEntries(t, out)
	assertEntry(t, entries, "apiproxy/")
	assertEntry(t, entries, "apiproxy/p.xml")
	assertEntry(t, entries, "apiproxy/policies/")
	assertEntry(t, entries, "apiproxy/policies/a.xml")
	assertNoEntry(t, entries, "apiproxy/policies/a.xml~")
	if entries["apiproxy/policies/a.xml"] != "<a/>" {
		t.Errorf("content = %q", entries["apiproxy/policies/a.xml"])
	}
}

func TestUnitGenerateArchiveBundleErrors(t *testing.T) {
	dir := unitSetup(t)

	// destination cannot be created
	if err := GenerateArchiveBundle(dir, filepath.Join(dir, "no", "such", "dir.zip"), false); err == nil {
		t.Error("expected error for bad destination")
	}
	// source does not exist
	if err := GenerateArchiveBundle(filepath.Join(dir, "missing"), filepath.Join(dir, "o.zip"), false); err == nil {
		t.Error("expected error for missing source")
	}
}

func TestUnitGenerateArchive(t *testing.T) {
	dir := unitSetup(t)
	src := filepath.Join(dir, "src", "bundle")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "f.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "f.txt~"), []byte("backup"), 0o600); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "out.zip")
	if err := GenerateArchive(src, out); err != nil {
		t.Fatalf("GenerateArchive returned error: %v", err)
	}
	entries := zipEntries(t, out)
	assertEntry(t, entries, "bundle/")
	assertEntry(t, entries, "bundle/sub/")
	assertEntry(t, entries, "bundle/sub/f.txt")
	assertNoEntry(t, entries, "bundle/f.txt~")
	if entries["bundle/sub/f.txt"] != "hello" {
		t.Errorf("content = %q", entries["bundle/sub/f.txt"])
	}
}

func TestUnitGenerateArchiveBadDestination(t *testing.T) {
	dir := unitSetup(t)
	if err := GenerateArchive(dir, filepath.Join(dir, "no", "such", "dir.zip")); err == nil {
		t.Fatal("expected error for bad destination")
	}
}

func TestUnitProxyCleanUp(t *testing.T) {
	dir := unitSetup(t)
	z := filepath.Join(dir, "apiproxy.zip")
	other := filepath.Join(dir, "other.zip")
	for _, p := range []string{z, other} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ProxyCleanUp()
	if _, err := os.Stat(z); !os.IsNotExist(err) {
		t.Errorf("apiproxy.zip should be removed, stat err = %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("other.zip should remain: %v", err)
	}
	// no file present: must not panic
	ProxyCleanUp()
}

func TestUnitSharedflowCleanUp(t *testing.T) {
	dir := unitSetup(t)
	z := filepath.Join(dir, "sharedflowbundle.zip")
	if err := os.WriteFile(z, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	SharedflowCleanUp()
	if _, err := os.Stat(z); !os.IsNotExist(err) {
		t.Errorf("sharedflowbundle.zip should be removed, stat err = %v", err)
	}
	SharedflowCleanUp()
}

func TestUnitSetDescription(t *testing.T) {
	dir := t.TempDir()
	xml := `<?xml version="1.0" encoding="UTF-8"?><APIProxy name="p" revision="1"><Description>orig</Description></APIProxy>`
	if err := os.WriteFile(filepath.Join(dir, "p.xml"), []byte(xml), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetDescription(dir, "p", "added"); err != nil {
		t.Fatalf("SetDescription returned error: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "p.xml"))
	if !strings.Contains(string(got), "added") {
		t.Errorf("description not updated: %s", got)
	}
}

func TestUnitSetDescriptionErrors(t *testing.T) {
	dir := t.TempDir()
	if err := SetDescription(dir, "missing", "d"); err == nil {
		t.Error("expected error for missing file")
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.xml"), []byte("not xml <"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetDescription(dir, "bad", "d"); err == nil {
		t.Error("expected error for invalid XML")
	}
}

func TestUnitSetSharedFlowDescription(t *testing.T) {
	dir := t.TempDir()
	xml := `<?xml version="1.0" encoding="UTF-8"?><SharedFlowBundle name="sf" revision="1"><Description>orig</Description></SharedFlowBundle>`
	if err := os.WriteFile(filepath.Join(dir, "sf.xml"), []byte(xml), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetSharedFlowDescription(dir, "sf", "added"); err != nil {
		t.Fatalf("SetSharedFlowDescription returned error: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "sf.xml"))
	if !strings.Contains(string(got), "orig added") {
		t.Errorf("description not appended: %s", got)
	}
}

func TestUnitSetSharedFlowDescriptionErrors(t *testing.T) {
	dir := t.TempDir()
	if err := SetSharedFlowDescription(dir, "missing", "d"); err == nil {
		t.Error("expected error for missing file")
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.xml"), []byte("not xml <"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetSharedFlowDescription(dir, "bad", "d"); err == nil {
		t.Error("expected error for invalid XML")
	}
}

func TestUnitGetApiProxyFolder(t *testing.T) {
	cases := []struct{ in, wantFolder, wantFile string }{
		{"apiproxy/proxies/default.xml", "apiproxy/proxies", "apiproxy/proxies/default.xml"},
		{"repo/path/apiproxy/policies/a.xml", "apiproxy/policies", "apiproxy/policies/a.xml"},
		{"apiproxy/p.xml", "apiproxy", "apiproxy/p.xml"},
	}
	for _, c := range cases {
		folder, file := getApiProxyFolder(c.in)
		if folder != c.wantFolder || file != c.wantFile {
			t.Errorf("getApiProxyFolder(%q) = (%q, %q), want (%q, %q)", c.in, folder, file, c.wantFolder, c.wantFile)
		}
	}
}

func TestUnitGetSharedflowFolder(t *testing.T) {
	cases := []struct{ in, wantFolder, wantFile string }{
		{"sharedflowbundle/policies/a.xml", "sharedflowbundle/policies", "sharedflowbundle/policies/a.xml"},
		{"repo/x/sharedflowbundle/sharedflows/default.xml", "sharedflowbundle/sharedflows", "sharedflowbundle/sharedflows/default.xml"},
	}
	for _, c := range cases {
		folder, file := getSharedflowFolder(c.in)
		if folder != c.wantFolder || file != c.wantFile {
			t.Errorf("getSharedflowFolder(%q) = (%q, %q), want (%q, %q)", c.in, folder, file, c.wantFolder, c.wantFile)
		}
	}
}
