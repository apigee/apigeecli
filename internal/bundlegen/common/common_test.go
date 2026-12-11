// Copyright 2021 Google LLC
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

package common

import (
	"encoding/xml"
	"strings"
	"testing"
)

func marshal(t *testing.T, v interface{}) string {
	t.Helper()
	out, err := xml.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	return string(out)
}

func assertContains(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, body)
		}
	}
}

func TestStepDef(t *testing.T) {
	out := marshal(t, StepDef{Name: "Verify-API-Key"})
	assertContains(t, out, "<StepDef>", "<Name>Verify-API-Key</Name>")
}

func TestPreFlowDef(t *testing.T) {
	pf := PreFlowDef{Name: "PreFlow"}
	pf.Request.Step = append(pf.Request.Step, &StepDef{Name: "A"})
	pf.Response.Step = append(pf.Response.Step, &StepDef{Name: "B"})

	out := marshal(t, pf)
	assertContains(t, out,
		`<PreFlow name="PreFlow">`,
		"<Request>", "<Name>A</Name>", "</Request>",
		"<Response>", "<Name>B</Name>", "</Response>",
	)
	if strings.Index(out, "<Request>") > strings.Index(out, "<Response>") {
		t.Errorf("expected Request before Response")
	}
}

func TestPostFlowDef(t *testing.T) {
	pf := PostFlowDef{Name: "PostFlow"}
	pf.Request.Step = append(pf.Request.Step, &StepDef{Name: "A"})
	pf.Response.Step = append(pf.Response.Step, &StepDef{Name: "B"})

	out := marshal(t, pf)
	assertContains(t, out,
		`<PostFlow name="PostFlow">`,
		"<Name>A</Name>", "<Name>B</Name>",
	)
}

func TestPreAndPostFlowEmpty(t *testing.T) {
	assertContains(t, marshal(t, PreFlowDef{Name: "PreFlow"}), `<PreFlow name="PreFlow">`, "<Request></Request>", "<Response></Response>")
	assertContains(t, marshal(t, PostFlowDef{Name: "PostFlow"}), `<PostFlow name="PostFlow">`, "<Request></Request>", "<Response></Response>")
}

func TestFlowDef(t *testing.T) {
	flow := FlowDef{Name: "getPets", Description: "List pets"}
	flow.Condition.ConditionData = `(request.verb = "GET")`
	flow.Request.Step = append(flow.Request.Step, &StepDef{Name: "ReqStep"})
	flow.Response.Step = append(flow.Response.Step, &StepDef{Name: "RespStep"})

	out := marshal(t, flow)
	assertContains(t, out,
		`<Flow name="getPets">`,
		"<Description>List pets</Description>",
		"<Name>ReqStep</Name>",
		"<Name>RespStep</Name>",
		`<Condition>(request.verb = "GET")</Condition>`,
	)
}

func TestFlowDef_OmitsEmptyDescription(t *testing.T) {
	out := marshal(t, FlowDef{Name: "op"})
	if strings.Contains(out, "<Description>") {
		t.Errorf("expected no Description element, got:\n%s", out)
	}
}

func TestConditionDef_InnerXMLNotEscaped(t *testing.T) {
	out := marshal(t, ConditionDef{ConditionData: `a < b & "c"`})
	assertContains(t, out, `a < b & "c"`)
}

func TestFlowsDef(t *testing.T) {
	flows := FlowsDef{Flow: []FlowDef{{Name: "one"}, {Name: "two"}}}
	out := marshal(t, flows)
	assertContains(t, out, "<Flows>", `<Flow name="one">`, `<Flow name="two">`)
	if strings.Index(out, `"one"`) > strings.Index(out, `"two"`) {
		t.Errorf("expected flow order to be preserved")
	}
}

func TestFlowsDef_Empty(t *testing.T) {
	assertContains(t, marshal(t, FlowsDef{}), "<Flows></Flows>")
}

func TestRoundTrip(t *testing.T) {
	src := `<Flows><Flow name="f"><Description>d</Description>` +
		`<Request><Step><Name>s1</Name></Step></Request>` +
		`<Response></Response><Condition>x = 1</Condition></Flow></Flows>`
	var flows FlowsDef
	if err := xml.Unmarshal([]byte(src), &flows); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if len(flows.Flow) != 1 {
		t.Fatalf("expected 1 flow, got %d", len(flows.Flow))
	}
	f := flows.Flow[0]
	if f.Name != "f" || f.Description != "d" || f.Condition.ConditionData != "x = 1" {
		t.Errorf("unexpected flow %+v", f)
	}
	if len(f.Request.Step) != 1 || f.Request.Step[0].Name != "s1" {
		t.Errorf("unexpected request steps %+v", f.Request.Step)
	}
}
