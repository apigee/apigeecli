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

package sharedflowdef

import (
	"encoding/xml"
	"testing"
)

func FuzzSetDescriptionWithMarshal(f *testing.F) {
	f.Add(`<SharedFlowBundle name="sf" revision="1"><Description>existing</Description></SharedFlowBundle>`, "added")
	f.Add(`<SharedFlowBundle name="sf" revision="2"></SharedFlowBundle>`, "brand new")
	f.Add(`<SharedFlowBundle name=`, "x")
	f.Add("", "")
	f.Add(`<Other name="p"/>`, "<&>")
	f.Fuzz(func(t *testing.T, contents, description string) {
		out, err := SetDescriptionWithMarshal([]byte(contents), description)
		if err != nil {
			if out != nil {
				t.Errorf("expected nil output on error, got %q", out)
			}
			return
		}
		var parsed sharedFlowDef
		if err := xml.Unmarshal(out, &parsed); err != nil {
			t.Errorf("output is not valid XML: %v\n%s", err, out)
		}
	})
}
