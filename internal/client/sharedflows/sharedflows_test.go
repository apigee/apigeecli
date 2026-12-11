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

package sharedflows

import (
	"internal/client/clienttest"
	"net/http"
	"testing"
)

func TestListDeployments(t *testing.T) {
	rec := newRecorder(200, `{"deployments":[]}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListDeployments("my-sf"); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != sfBasePath+"/my-sf/deployments" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestListRevisionDeployments(t *testing.T) {
	rec := newRecorder(200, `{"deployments":[]}`)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListRevisionDeployments("my-sf", 2); err != nil {
		t.Fatalf("error: %v", err)
	}
	got := rec.last()
	if got.Method != http.MethodGet || got.Path != sfEnvPath+"/sharedflows/my-sf/revisions/2/deployments" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestListDeploymentsError(t *testing.T) {
	rec := newRecorder(500, errorBody)
	clienttest.SetupMockClient(t, rec)
	if _, err := ListDeployments("my-sf"); err == nil {
		t.Error("expected error on 500")
	}
}
