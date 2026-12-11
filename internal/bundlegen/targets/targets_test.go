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

package targets

import (
	"strings"
	"testing"
)

func resetTargets(t *testing.T) {
	t.Helper()
	TargetEndpoints = nil
	t.Cleanup(func() { TargetEndpoints = nil })
}

func mustGet(t *testing.T, index int) string {
	t.Helper()
	if len(TargetEndpoints) <= index {
		t.Fatalf("expected at least %d target endpoints, got %d", index+1, len(TargetEndpoints))
	}
	body, err := GetTargetEndpoint(TargetEndpoints[index])
	if err != nil {
		t.Fatalf("GetTargetEndpoint returned error: %v", err)
	}
	return body
}

func assertContains(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, body)
		}
	}
}

func assertNotContains(t *testing.T, body string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(body, s) {
			t.Errorf("expected output not to contain %q, got:\n%s", s, body)
		}
	}
}

func TestNewTargetEndpoint_URL(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com/api", "", "", "", "", "")

	if len(TargetEndpoints) != 1 {
		t.Fatalf("expected 1 target endpoint, got %d", len(TargetEndpoints))
	}
	body := mustGet(t, 0)
	assertContains(t, body,
		`<TargetEndpoint name="default">`,
		`<PreFlow name="PreFlow">`,
		`<PostFlow name="PostFlow">`,
		`<URL>https://example.com/api</URL>`,
	)
	assertNotContains(t, body, "<LoadBalancer>", "<Authentication>")
}

func TestNewTargetEndpoint_TargetServer(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("ts", "", "/v1", "my-server", "", "", "")

	body := mustGet(t, 0)
	assertContains(t, body,
		`<TargetEndpoint name="ts">`,
		`<LoadBalancer>`,
		`<Server name="my-server">`,
		`<Path>/v1</Path>`,
	)
	assertNotContains(t, body, "<URL>")
}

func TestNewTargetEndpoint_URLTakesPrecedenceOverTargetServer(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("both", "https://example.com", "/v1", "my-server", "", "", "")

	body := mustGet(t, 0)
	assertContains(t, body, `<URL>https://example.com</URL>`)
	assertNotContains(t, body, "<LoadBalancer>", "my-server")
}

func TestNewTargetEndpoint_NoEndpointNoServer(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("empty", "", "", "", "", "", "")

	if len(TargetEndpoints) != 1 {
		t.Fatalf("expected 1 target endpoint, got %d", len(TargetEndpoints))
	}
	if TargetEndpoints[0].HTTPTargetConnection.URL != nil {
		t.Errorf("expected nil URL")
	}
	if TargetEndpoints[0].HTTPTargetConnection.LoadBalancer != nil {
		t.Errorf("expected nil LoadBalancer")
	}
}

func TestNewTargetEndpoint_GoogleAccessToken(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "",
		"https://www.googleapis.com/auth/cloud-platform", "", "")

	body := mustGet(t, 0)
	assertContains(t, body,
		`<Authentication>`,
		`<GoogleAccessToken>`,
		`<Scope>https://www.googleapis.com/auth/cloud-platform</Scope>`,
	)
	assertNotContains(t, body, "<GoogleIDToken>")
}

func TestNewTargetEndpoint_GoogleAccessTokenTakesPrecedenceOverIDToken(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "",
		"scope-a", "aud", "ref")

	body := mustGet(t, 0)
	assertContains(t, body, "<GoogleAccessToken>")
	assertNotContains(t, body, "<GoogleIDToken>")
}

func TestNewTargetEndpoint_GoogleIDTokenLiteralAudience(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "",
		"", "https://audience.example.com", "")

	body := mustGet(t, 0)
	assertContains(t, body,
		`<GoogleIDToken>`,
		`<IncludeEmail>true</IncludeEmail>`,
		`https://audience.example.com</Audience>`,
	)
	assertNotContains(t, body, "<GoogleAccessToken>", "useTargetUrl")
}

func TestNewTargetEndpoint_GoogleIDTokenRefAudience(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "",
		"", "", "request.header.aud")

	body := mustGet(t, 0)
	assertContains(t, body,
		`<GoogleIDToken>`,
		`ref="request.header.aud"`,
		`useTargetUrl="true"`,
	)
}

func TestNewTargetEndpoint_LiteralAudienceTakesPrecedenceOverRef(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "",
		"", "literal-aud", "some.ref")

	body := mustGet(t, 0)
	assertContains(t, body, "literal-aud</Audience>")
	assertNotContains(t, body, `ref="some.ref"`, "useTargetUrl")
}

func TestNewTargetEndpoint_Multiple(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("a", "https://a.example.com", "", "", "", "", "")
	NewTargetEndpoint("b", "https://b.example.com", "", "", "", "", "")

	if len(TargetEndpoints) != 2 {
		t.Fatalf("expected 2 target endpoints, got %d", len(TargetEndpoints))
	}
	assertContains(t, mustGet(t, 0), `name="a"`, "https://a.example.com")
	assertContains(t, mustGet(t, 1), `name="b"`, "https://b.example.com")
}

func TestGetTargetEndpoint_Zero(t *testing.T) {
	resetTargets(t)
	body, err := GetTargetEndpoint(targetEndpointDef{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertContains(t, body, "<TargetEndpoint")
}

func TestIsExists(t *testing.T) {
	resetTargets(t)
	if IsExists("default") {
		t.Errorf("expected IsExists to be false on empty state")
	}
	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")
	if !IsExists("default") {
		t.Errorf("expected IsExists(default) to be true")
	}
	if IsExists("other") {
		t.Errorf("expected IsExists(other) to be false")
	}
	if IsExists("") {
		t.Errorf("expected IsExists(\"\") to be false")
	}
}

func TestAddTargetEndpointProperty(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")
	AddTargetEndpointProperty("default", "success.codes", "1xx,2xx")
	AddTargetEndpointProperty("default", "io.timeout.millis", "5000")

	props := TargetEndpoints[0].HTTPTargetConnection.Properties.Property
	if len(props) != 2 {
		t.Fatalf("expected 2 properties, got %d", len(props))
	}
	body := mustGet(t, 0)
	assertContains(t, body,
		`<Property name="success.codes">1xx,2xx</Property>`,
		`<Property name="io.timeout.millis">5000</Property>`,
	)
}

func TestAddTargetEndpointProperty_UnknownEndpoint(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")
	AddTargetEndpointProperty("missing", "k", "v")

	if n := len(TargetEndpoints[0].HTTPTargetConnection.Properties.Property); n != 0 {
		t.Errorf("expected no properties, got %d", n)
	}
}

func TestAddTargetEndpointProperty_OnlyMatchingEndpoint(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("a", "https://a.example.com", "", "", "", "", "")
	NewTargetEndpoint("b", "https://b.example.com", "", "", "", "", "")
	AddTargetEndpointProperty("b", "k", "v")

	if n := len(TargetEndpoints[0].HTTPTargetConnection.Properties.Property); n != 0 {
		t.Errorf("endpoint a: expected 0 properties, got %d", n)
	}
	if n := len(TargetEndpoints[1].HTTPTargetConnection.Properties.Property); n != 1 {
		t.Errorf("endpoint b: expected 1 property, got %d", n)
	}
}

func TestAddFlow(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")
	if err := AddFlow("default", "getPets", "/pets", "get", "List pets"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	body := mustGet(t, 0)
	assertContains(t, body,
		`<Flow name="getPets">`,
		`<Description>List pets</Description>`,
		`(proxy.pathsuffix MatchesPath "/pets") and (request.verb = "GET")`,
	)
}

func TestAddFlow_NoDescriptionNoCondition(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")
	if err := AddFlow("default", "op", "", "", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	flow := TargetEndpoints[0].Flows.Flow[0]
	if flow.Name != "op" {
		t.Errorf("expected flow name op, got %q", flow.Name)
	}
	if flow.Description != "" {
		t.Errorf("expected empty description, got %q", flow.Description)
	}
	if flow.Condition.ConditionData != "" {
		t.Errorf("expected empty condition, got %q", flow.Condition.ConditionData)
	}
}

func TestAddFlow_ConditionRequiresPathAndMethod(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")
	_ = AddFlow("default", "pathOnly", "/pets", "", "")
	_ = AddFlow("default", "methodOnly", "", "post", "")

	for _, flow := range TargetEndpoints[0].Flows.Flow {
		if flow.Condition.ConditionData != "" {
			t.Errorf("flow %s: expected no condition, got %q", flow.Name, flow.Condition.ConditionData)
		}
	}
}

func TestAddFlow_UnknownEndpoint(t *testing.T) {
	resetTargets(t)
	err := AddFlow("missing", "op", "/p", "get", "")
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Errorf("expected error to name endpoint, got %v", err)
	}
}

func TestAddFlow_MultipleFlowsOrder(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")
	_ = AddFlow("default", "first", "/a", "get", "")
	_ = AddFlow("default", "second", "/b", "put", "")

	flows := TargetEndpoints[0].Flows.Flow
	if len(flows) != 2 || flows[0].Name != "first" || flows[1].Name != "second" {
		t.Errorf("unexpected flows: %+v", flows)
	}
}

func TestAddStepToFlowRequest(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")
	_ = AddFlow("default", "getPets", "/pets", "get", "")
	_ = AddFlow("default", "other", "/other", "get", "")

	if err := AddStepToFlowRequest("default", "Verify-API-Key", "getPets"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := AddStepToFlowRequest("default", "Quota", "getPets"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	steps := TargetEndpoints[0].Flows.Flow[0].Request.Step
	if len(steps) != 2 || steps[0].Name != "Verify-API-Key" || steps[1].Name != "Quota" {
		t.Errorf("unexpected steps: %+v", steps)
	}
	if n := len(TargetEndpoints[0].Flows.Flow[1].Request.Step); n != 0 {
		t.Errorf("expected other flow to have 0 steps, got %d", n)
	}
	assertContains(t, mustGet(t, 0), "<Step>", "<Name>Verify-API-Key</Name>", "<Name>Quota</Name>")
}

func TestAddStepToFlowRequest_Errors(t *testing.T) {
	resetTargets(t)
	if err := AddStepToFlowRequest("default", "s", "f"); err == nil {
		t.Errorf("expected error for empty state")
	}

	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")
	_ = AddFlow("default", "getPets", "/pets", "get", "")

	if err := AddStepToFlowRequest("missing", "s", "getPets"); err == nil {
		t.Errorf("expected error for unknown endpoint")
	}
	err := AddStepToFlowRequest("default", "s", "missingFlow")
	if err == nil {
		t.Fatalf("expected error for unknown flow")
	}
	if !strings.Contains(err.Error(), "default") {
		t.Errorf("expected error to mention endpoint, got %v", err)
	}
}

// AddStepToPreFlowRequest ranges over TargetEndpoints by value, so its append
// modifies a copy of the endpoint. This test checks that the call is safe for
// known and unknown endpoints and that it never corrupts other state.
func TestAddStepToPreFlowRequest(t *testing.T) {
	resetTargets(t)
	NewTargetEndpoint("default", "https://example.com", "", "", "", "", "")

	AddStepToPreFlowRequest("Step1", "default")
	AddStepToPreFlowRequest("Step1", "missing")

	if len(TargetEndpoints) != 1 {
		t.Fatalf("expected 1 target endpoint, got %d", len(TargetEndpoints))
	}
	if n := len(TargetEndpoints[0].PostFlow.Request.Step); n != 0 {
		t.Errorf("expected no PostFlow steps, got %d", n)
	}
	if n := len(TargetEndpoints[0].Flows.Flow); n != 0 {
		t.Errorf("expected no flows, got %d", n)
	}
}

func TestAddStepToPreFlowRequest_EmptyState(t *testing.T) {
	resetTargets(t)
	AddStepToPreFlowRequest("Step1", "default")
	if len(TargetEndpoints) != 0 {
		t.Errorf("expected no target endpoints")
	}
}

func TestGetIntegrationEndpoint(t *testing.T) {
	body := GetIntegrationEndpoint()
	assertContains(t, body,
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`,
		`<IntegrationEndpoint name="default">`,
		`<AsyncExecution>false</AsyncExecution>`,
		`</IntegrationEndpoint>`,
	)
}

func TestSetString(t *testing.T) {
	p := setString("abc")
	if p == nil || *p != "abc" {
		t.Errorf("expected pointer to abc, got %v", p)
	}
	q := setString("abc")
	if p == q {
		t.Errorf("expected distinct pointers")
	}
}
