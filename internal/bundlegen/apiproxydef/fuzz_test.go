// Copyright 2020 Google LLC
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

package apiproxydef

import (
	"encoding/xml"
	"strings"
	"testing"
)

func checkProxyXML(t *testing.T) {
	t.Helper()
	out, err := GetAPIProxy()
	if err != nil {
		t.Fatalf("GetAPIProxy returned error: %v", err)
	}
	if !strings.HasPrefix(out, "<APIProxy") {
		t.Errorf("output does not start with <APIProxy: %q", out)
	}
	var parsed apiProxyDef
	if err := xml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Errorf("output is not valid XML: %v\n%s", err, out)
	}
}

func FuzzSetDescription(f *testing.F) {
	f.Add("a test proxy")
	f.Add("")
	f.Add("<b>&amp;</b>")
	f.Add("quote \" and ' and \x00 and \xff")
	f.Fuzz(func(t *testing.T, input string) {
		apiProxy = apiProxyDef{}
		SetDescription(input)
		checkProxyXML(t)
	})
}

func FuzzAddPolicy(f *testing.F) {
	f.Add("verify-key")
	f.Add("")
	f.Add("<Policy>")
	f.Add("a&b")
	f.Fuzz(func(t *testing.T, input string) {
		apiProxy = apiProxyDef{}
		AddPolicy(input)
		AddPolicy(input) // duplicates must be ignored
		if len(apiProxy.Policies.Policy) != 1 {
			t.Errorf("expected 1 policy, got %d", len(apiProxy.Policies.Policy))
		}
		checkProxyXML(t)
	})
}

func FuzzGetAPIProxy(f *testing.F) {
	f.Add("my-proxy")
	f.Add("")
	f.Add("name\"with<markup>&")
	f.Add("\x00\xff\xfe")
	f.Fuzz(func(t *testing.T, input string) {
		apiProxy = apiProxyDef{}
		SetDisplayName(input)
		SetRevision(input)
		SetDescription(input)
		SetBasePath(input)
		SetConfigurationVersion()
		AddPolicy(input)
		AddProxyEndpoint(input)
		AddTargetEndpoint(input)
		AddIntegrationEndpoint(input)
		AddResource(input, "jsc")
		SetCreatedAt()
		SetLastModifiedAt()
		checkProxyXML(t)
	})
}
