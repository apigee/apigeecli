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
	"internal/apiclient"
	"internal/client/clienttest"
	"net/http"
	"testing"
)

const proxyName = "test"

func TestListProxyDeployments(t *testing.T) {
	rec := newRecorder(200, `{"deployments":[]}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListProxyDeployments(proxyName); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != apisBasePath+"/test/deployments" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestListProxyDeploymentsError(t *testing.T) {
	clienttest.SetupMockClient(t, newRecorder(500, `{"error":{"code":500,"message":"boom"}}`))
	if _, err := ListProxyDeployments(proxyName); err == nil {
		t.Error("expected error on 500")
	}
}

func TestListProxyRevisionDeployments(t *testing.T) {
	rec := newRecorder(200, `{"deployments":[]}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListProxyRevisionDeployments(proxyName, 1); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	want := "/v1/organizations/test-org/environments/test-env/apis/test/revisions/1/deployments"
	if got.Method != http.MethodGet || got.Path != want {
		t.Errorf("got %s %s, want GET %s", got.Method, got.Path, want)
	}
}

func TestListProxyRevisionDeploymentsNoEnv(t *testing.T) {
	rec := newRecorder(200, `{}`)
	clienttest.SetupMockClient(t, rec)
	apiclient.SetApigeeEnv("")
	if _, err := ListProxyRevisionDeployments(proxyName, 1); err == nil {
		t.Error("expected env error")
	}
	if rec.count() != 0 {
		t.Errorf("no requests expected, got %d", rec.count())
	}
}
