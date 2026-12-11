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

const kvmName = "test"

func TestCreateProxyKVM(t *testing.T) {
	rec := newRecorder(200, `{"name":"test"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := CreateProxyKVM(proxyName, kvmName, true); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodPost || got.Path != apisBasePath+"/test/keyvaluemaps" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
	if !strings.Contains(got.Body, `"name":"test"`) || !strings.Contains(got.Body, `"encrypted":true`) {
		t.Errorf("unexpected body: %s", got.Body)
	}
}

func TestListProxyKVM(t *testing.T) {
	rec := newRecorder(200, `["test"]`)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListProxyKVM(proxyName); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != apisBasePath+"/test/keyvaluemaps" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestDeleteProxyKVM(t *testing.T) {
	rec := newRecorder(200, `{"name":"test"}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := DeleteProxyKVM(proxyName, kvmName); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodDelete || !strings.HasSuffix(got.Path, "/keyvaluemaps/"+kvmName) {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestProxyKVMErrors(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{"error":{"code":500,"message":"boom"}}`))
	if _, err := CreateProxyKVM(proxyName, kvmName, false); err == nil {
		t.Error("CreateProxyKVM: expected error")
	}
	if _, err := ListProxyKVM(proxyName); err == nil {
		t.Error("ListProxyKVM: expected error")
	}
	if _, err := DeleteProxyKVM(proxyName, kvmName); err == nil {
		t.Error("DeleteProxyKVM: expected error")
	}
}
