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

package policies

import (
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf8"
)

// xmlSafe reports whether s can be spliced into an XML attribute or text node
// without escaping. The generators build policies by string substitution and do
// not escape their arguments, so inputs with markup characters or characters
// outside the XML character range are not valid arguments.
func xmlSafe(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		switch {
		case strings.ContainsRune("<>&\"'", r):
			return false
		case r == '\t' || r == '\n':
		case r < 0x20, r == 0x7f, r == 0xFFFE, r == 0xFFFF, r == utf8.RuneError:
			return false
		}
	}
	return true
}

func checkPolicyXML(t *testing.T, out string) {
	t.Helper()
	if !strings.Contains(out, "<?xml") {
		t.Errorf("output has no XML declaration:\n%s", out)
	}
	var v struct {
		XMLName xml.Name
	}
	if err := xml.Unmarshal([]byte(out), &v); err != nil {
		t.Errorf("output is not valid XML: %v\n%s", err, out)
	}
}

func FuzzAddQuotaPolicy(f *testing.F) {
	f.Add("Quota-1")
	f.Add("")
	f.Add("my policy")
	f.Add("step1")
	f.Add("ref.value")
	f.Add("1000")
	f.Fuzz(func(t *testing.T, input string) {
		if !xmlSafe(input) {
			t.Skip()
		}
		// Exercise every branch: step-name config, then refs, then literals.
		outs := []string{
			AddQuotaPolicy(input, input, "", "", "", "", "", "", "", ""),
			AddQuotaPolicy(input, "", input, "", input, "", input, "", input, ""),
			AddQuotaPolicy(input, "", "", input, "", input, "", input, "", input),
			AddQuotaPolicy(input, "", "", "", "", "", "", "", "", ""),
		}
		for _, out := range outs {
			checkPolicyXML(t, out)
		}
	})
}

func FuzzAddVerifyApiKeyPolicy(f *testing.F) {
	f.Add("header", "1", "x-api-key")
	f.Add("query", "2", "apikey")
	f.Add("", "", "")
	f.Add("other", "name with space", "key.name")
	f.Fuzz(func(t *testing.T, location, policyName, keyName string) {
		if !xmlSafe(location) || !xmlSafe(policyName) || !xmlSafe(keyName) {
			t.Skip()
		}
		checkPolicyXML(t, AddVerifyApiKeyPolicy(location, policyName, keyName))
	})
}

func FuzzAddSpikeArrestPolicy(f *testing.F) {
	f.Add("Spike-Arrest-1", "client.ip", "", "")
	f.Add("sa", "", "rate.ref", "")
	f.Add("sa", "", "", "10ps")
	f.Add("", "", "", "")
	f.Fuzz(func(t *testing.T, policyName, identifierRef, rateRef, rateLiteral string) {
		if !xmlSafe(policyName) || !xmlSafe(identifierRef) || !xmlSafe(rateRef) || !xmlSafe(rateLiteral) {
			t.Skip()
		}
		checkPolicyXML(t, AddSpikeArrestPolicy(policyName, identifierRef, rateRef, rateLiteral))
	})
}
