// Copyright 2022 Google LLC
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

package apis

import (
	"internal/client/clienttest"
	"net/http"
	"strings"
	"testing"
)

const debugBasePath = "/v1/organizations/test-org/environments/test-env/apis/test/revisions/1/debugsessions"

func TestListTraceSession(t *testing.T) {
	rec := newRecorder(200, `[]`)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListTraceSession(proxyName, 1); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != debugBasePath {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestCreateTraceSession(t *testing.T) {
	rec := newRecorder(200, `{"name":"s1"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := CreateTraceSession(proxyName, 1, map[string]string{"request.header.x": "y"}); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != debugBasePath || got.Query != "timeout=567" {
		t.Errorf("got %s %s ?%s", got.Method, got.Path, got.Query)
	}
	if !strings.Contains(got.Body, "request.header.x") {
		t.Errorf("filter missing from body: %s", got.Body)
	}
}

func TestCreateTraceSessionNoFilter(t *testing.T) {
	rec := newRecorder(200, `{"name":"s1"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := CreateTraceSession(proxyName, 1, nil); err != nil {
		t.Fatalf("error: %v", err)
	}
	if got := rec.last(); got.Body != "{}" {
		t.Errorf("body = %q, want {}", got.Body)
	}
}

func TestGetTraceSession(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := GetTraceSession(proxyName, 1, "s1", ""); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Path != debugBasePath+"/s1/data" || got.Query != "limit=20" {
		t.Errorf("got %s ?%s", got.Path, got.Query)
	}
	if _, err := GetTraceSession(proxyName, 1, "s1", "m1"); err != nil {
		t.Fatalf("error: %v", err)
	}
	if got := rec.last(); got.Path != debugBasePath+"/s1/data/m1" || got.Query != "" {
		t.Errorf("got %s ?%s", got.Path, got.Query)
	}
}

func TestTraceSessionErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{"error":{"code":500,"message":"boom"}}`))
	if _, err := ListTraceSession(proxyName, 1); err == nil {
		t.Error("ListTraceSession: expected error")
	}
	if _, err := CreateTraceSession(proxyName, 1, nil); err == nil {
		t.Error("CreateTraceSession: expected error")
	}
	if _, err := GetTraceSession(proxyName, 1, "s1", ""); err == nil {
		t.Error("GetTraceSession: expected error")
	}
}
