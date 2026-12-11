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

package envgroups

import (
	"internal/client/clienttest"
	"os"
	"testing"
)

const name = "test"

func TestCreate(t *testing.T) {
	hostnames := []string{"api.example1.com", "api.example2.com"}
	if err := clienttest.TestSetup(clienttest.ENV_REQD,
		clienttest.SITEID_NOT_REQD, clienttest.CLIPATH_NOT_REQD); err != nil {
		t.Skip("skipping integration test:", err)
	}
	if _, err := Create(name, hostnames); err != nil {
		t.Fatalf("%v", err)
	}
}

func TestGet(t *testing.T) {
	if err := clienttest.TestSetup(clienttest.ENV_REQD,
		clienttest.SITEID_NOT_REQD, clienttest.CLIPATH_NOT_REQD); err != nil {
		t.Skip("skipping integration test:", err)
	}
	if _, err := Get(name); err != nil {
		t.Fatalf("%v", err)
	}
}

func TestList(t *testing.T) {
	if err := clienttest.TestSetup(clienttest.ENV_REQD,
		clienttest.SITEID_NOT_REQD, clienttest.CLIPATH_NOT_REQD); err != nil {
		t.Skip("skipping integration test:", err)
	}
	if _, err := List(); err != nil {
		t.Fatalf("%v", err)
	}
}

func TestAttach(t *testing.T) {
	if err := clienttest.TestSetup(clienttest.ENV_REQD,
		clienttest.SITEID_NOT_REQD, clienttest.CLIPATH_NOT_REQD); err != nil {
		t.Skip("skipping integration test:", err)
	}
	env := os.Getenv("APIGEE_ENV")
	if _, err := Attach(name, env); err != nil {
		t.Fatalf("%v", err)
	}
}

func TestListAttach(t *testing.T) {
	if err := clienttest.TestSetup(clienttest.ENV_REQD,
		clienttest.SITEID_NOT_REQD, clienttest.CLIPATH_NOT_REQD); err != nil {
		t.Skip("skipping integration test:", err)
	}
	if _, err := ListAttach(name); err != nil {
		t.Fatalf("%v", err)
	}
}

func TestPatchHosts(t *testing.T) {
	hostnames := []string{"api.example4.com", "api.example3.com"}
	if err := clienttest.TestSetup(clienttest.ENV_REQD,
		clienttest.SITEID_NOT_REQD, clienttest.CLIPATH_NOT_REQD); err != nil {
		t.Skip("skipping integration test:", err)
	}
	if _, err := PatchHosts(name, hostnames); err != nil {
		t.Fatalf("%v", err)
	}
}

func TestDetachEnvironment(t *testing.T) {
	if err := clienttest.TestSetup(clienttest.ENV_REQD,
		clienttest.SITEID_NOT_REQD, clienttest.CLIPATH_NOT_REQD); err != nil {
		t.Skip("skipping integration test:", err)
	}
	env := os.Getenv("APIGEE_ENV")
	if _, err := DetachEnvironment(name, env); err != nil {
		t.Fatalf("%v", err)
	}
}

func TestDelete(t *testing.T) {
	if err := clienttest.TestSetup(clienttest.ENV_REQD,
		clienttest.SITEID_NOT_REQD, clienttest.CLIPATH_NOT_REQD); err != nil {
		t.Skip("skipping integration test:", err)
	}
	if _, err := Delete(name); err != nil {
		t.Fatalf("%v", err)
	}
}
