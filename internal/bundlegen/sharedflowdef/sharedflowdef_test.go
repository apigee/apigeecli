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
	"strings"
	"testing"
)

func TestSetDescriptionWithMarshal(t *testing.T) {
	input := `<SharedFlowBundle name="sf" revision="1"><Description>existing</Description></SharedFlowBundle>`
	out, err := SetDescriptionWithMarshal([]byte(input), "added")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := string(out)
	for _, want := range []string{"<Description>existing added</Description>", `name="sf"`, `revision="1"`, "<SharedFlowBundle"} {
		if !strings.Contains(s, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, s)
		}
	}
}

func TestSetDescriptionWithMarshalEmptyDescription(t *testing.T) {
	input := `<SharedFlowBundle name="sf" revision="2"></SharedFlowBundle>`
	out, err := SetDescriptionWithMarshal([]byte(input), "brand new")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(string(out), "<Description>brand new</Description>") {
		t.Errorf("description not set, got:\n%s", out)
	}
}

func TestSetDescriptionWithMarshalPreservesChildren(t *testing.T) {
	input := `<SharedFlowBundle name="sf" revision="1"><Policies><Policy>p1</Policy></Policies><SharedFlows><SharedFlow>default</SharedFlow></SharedFlows></SharedFlowBundle>`
	out, err := SetDescriptionWithMarshal([]byte(input), "d")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := string(out)
	for _, want := range []string{"<Policy>p1</Policy>", "<SharedFlow>default</SharedFlow>"} {
		if !strings.Contains(s, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, s)
		}
	}
}

func TestSetDescriptionWithMarshalInvalidXML(t *testing.T) {
	out, err := SetDescriptionWithMarshal([]byte("<SharedFlowBundle name="), "x")
	if err == nil {
		t.Error("expected error for invalid XML")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %q", out)
	}
}

func TestSetDescriptionWithMarshalEmptyInput(t *testing.T) {
	if _, err := SetDescriptionWithMarshal([]byte(""), "x"); err == nil {
		t.Error("expected error for empty input")
	}
}

func TestSetDescriptionWithMarshalWrongRoot(t *testing.T) {
	if _, err := SetDescriptionWithMarshal([]byte(`<Other name="p"/>`), "x"); err == nil {
		t.Error("expected error for wrong root element")
	}
}
