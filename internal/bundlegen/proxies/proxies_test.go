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

package proxies

import (
	"strings"
	"testing"
)

func resetProxy(t *testing.T) {
	t.Helper()
	proxyEndpoint = proxyEndpointDef{}
	t.Cleanup(func() { proxyEndpoint = proxyEndpointDef{} })
}

func mustGet(t *testing.T) string {
	t.Helper()
	body, err := GetProxyEndpoint()
	if err != nil {
		t.Fatalf("GetProxyEndpoint returned error: %v", err)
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

func TestGetProxyEndpoint_Zero(t *testing.T) {
	resetProxy(t)
	body := mustGet(t)
	assertContains(t, body, "<ProxyEndpoint")
}

func TestNewProxyEndpoint_Target(t *testing.T) {
	resetProxy(t)
	NewProxyEndpoint("/v1/pets", true)

	body := mustGet(t)
	assertContains(t, body,
		`<ProxyEndpoint name="default">`,
		`<PreFlow name="PreFlow">`,
		`<PostFlow name="PostFlow">`,
		`<BasePath>/v1/pets</BasePath>`,
		`<RouteRule name="default">`,
		`<TargetEndpoint>default</TargetEndpoint>`,
	)
	assertNotContains(t, body, "<IntegrationEndpoint>default</IntegrationEndpoint>")
}

func TestNewProxyEndpoint_Integration(t *testing.T) {
	resetProxy(t)
	NewProxyEndpoint("/v1", false)

	body := mustGet(t)
	assertContains(t, body,
		`<BasePath>/v1</BasePath>`,
		`<IntegrationEndpoint>default</IntegrationEndpoint>`,
	)
	assertNotContains(t, body, "<TargetEndpoint>default</TargetEndpoint>")
}

func TestNewProxyEndpoint_FieldsSet(t *testing.T) {
	resetProxy(t)
	NewProxyEndpoint("/base", true)

	if proxyEndpoint.Name != "default" {
		t.Errorf("unexpected name %q", proxyEndpoint.Name)
	}
	if proxyEndpoint.HTTPProxyConnection.BasePath != "/base" {
		t.Errorf("unexpected base path %q", proxyEndpoint.HTTPProxyConnection.BasePath)
	}
	if len(proxyEndpoint.RouteRule) != 1 {
		t.Fatalf("expected 1 route rule, got %d", len(proxyEndpoint.RouteRule))
	}
	rr := proxyEndpoint.RouteRule[0]
	if rr.TargetEndpoint == nil || *rr.TargetEndpoint != "default" {
		t.Errorf("unexpected target endpoint %v", rr.TargetEndpoint)
	}
	if rr.IntegrationEndpoint != nil {
		t.Errorf("expected nil integration endpoint")
	}
}

func TestNewProxyEndpoint_ResetBetweenTests(t *testing.T) {
	resetProxy(t)
	if len(proxyEndpoint.RouteRule) != 0 || proxyEndpoint.Name != "" {
		t.Fatalf("state leaked from previous test: %+v", proxyEndpoint)
	}
}

func TestAddFlow(t *testing.T) {
	resetProxy(t)
	NewProxyEndpoint("/v1", true)
	AddFlow("getPets", "/pets", "get", "List pets")

	body := mustGet(t)
	assertContains(t, body,
		`<Flow name="getPets">`,
		`<Description>List pets</Description>`,
		`(proxy.pathsuffix MatchesPath "/pets") and (request.verb = "GET")`,
	)
	// GetProxyEndpoint must unescape quotes.
	assertNotContains(t, body, "&#34;")
}

func TestAddFlow_NoDescriptionNoCondition(t *testing.T) {
	resetProxy(t)
	AddFlow("op", "", "", "")

	if len(proxyEndpoint.Flows.Flow) != 1 {
		t.Fatalf("expected 1 flow, got %d", len(proxyEndpoint.Flows.Flow))
	}
	flow := proxyEndpoint.Flows.Flow[0]
	if flow.Name != "op" || flow.Description != "" || flow.Condition.ConditionData != "" {
		t.Errorf("unexpected flow: %+v", flow)
	}
}

func TestAddFlow_ConditionRequiresPathAndMethod(t *testing.T) {
	resetProxy(t)
	AddFlow("pathOnly", "/pets", "", "")
	AddFlow("methodOnly", "", "post", "")

	for _, flow := range proxyEndpoint.Flows.Flow {
		if flow.Condition.ConditionData != "" {
			t.Errorf("flow %s: expected no condition, got %q", flow.Name, flow.Condition.ConditionData)
		}
	}
}

func TestAddFlow_MethodUppercased(t *testing.T) {
	resetProxy(t)
	AddFlow("op", "/x", "dElEtE", "")
	if got := proxyEndpoint.Flows.Flow[0].Condition.ConditionData; !strings.Contains(got, `request.verb = "DELETE"`) {
		t.Errorf("unexpected condition %q", got)
	}
}

func TestFlowExists(t *testing.T) {
	resetProxy(t)
	if FlowExists("getPets") {
		t.Errorf("expected false on empty state")
	}
	AddFlow("getPets", "/pets", "get", "")
	if !FlowExists("getPets") {
		t.Errorf("expected true for getPets")
	}
	if FlowExists("other") {
		t.Errorf("expected false for other")
	}
	if FlowExists("") {
		t.Errorf("expected false for empty name")
	}
}

func TestAddStepToPreFlowRequest(t *testing.T) {
	resetProxy(t)
	NewProxyEndpoint("/v1", true)
	AddStepToPreFlowRequest("Verify-API-Key")
	AddStepToPreFlowRequest("Quota")

	steps := proxyEndpoint.PreFlow.Request.Step
	if len(steps) != 2 || steps[0].Name != "Verify-API-Key" || steps[1].Name != "Quota" {
		t.Fatalf("unexpected steps: %+v", steps)
	}
	body := mustGet(t)
	assertContains(t, body, "<Step>", "<Name>Verify-API-Key</Name>", "<Name>Quota</Name>")
	if strings.Index(body, "Verify-API-Key") > strings.Index(body, "Quota") {
		t.Errorf("expected step order to be preserved")
	}
}

func TestAddStepToFlowRequest(t *testing.T) {
	resetProxy(t)
	AddFlow("getPets", "/pets", "get", "")
	AddFlow("other", "/other", "get", "")

	if err := AddStepToFlowRequest("Spike-Arrest", "getPets"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := AddStepToFlowRequest("Quota", "getPets"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	steps := proxyEndpoint.Flows.Flow[0].Request.Step
	if len(steps) != 2 || steps[0].Name != "Spike-Arrest" || steps[1].Name != "Quota" {
		t.Errorf("unexpected steps: %+v", steps)
	}
	if n := len(proxyEndpoint.Flows.Flow[1].Request.Step); n != 0 {
		t.Errorf("expected other flow to have 0 steps, got %d", n)
	}
	assertContains(t, mustGet(t), "<Name>Spike-Arrest</Name>")
}

func TestAddStepToFlowRequest_NotFound(t *testing.T) {
	resetProxy(t)
	if err := AddStepToFlowRequest("s", "missing"); err == nil {
		t.Errorf("expected error on empty state")
	}
	AddFlow("getPets", "/pets", "get", "")
	err := AddStepToFlowRequest("s", "missing")
	if err == nil {
		t.Fatalf("expected error for unknown flow")
	}
	if !strings.Contains(err.Error(), "flow name not found") {
		t.Errorf("unexpected error %v", err)
	}
}

func TestAddRoute(t *testing.T) {
	resetProxy(t)
	NewProxyEndpoint("/v1", true)
	AddRoute("secondary", "target2", `request.header.x = "y"`)

	if len(proxyEndpoint.RouteRule) != 2 {
		t.Fatalf("expected 2 route rules, got %d", len(proxyEndpoint.RouteRule))
	}
	body := mustGet(t)
	assertContains(t, body,
		`<RouteRule name="secondary">`,
		`<TargetEndpoint>target2</TargetEndpoint>`,
		`<Condition>request.header.x = "y"</Condition>`,
	)
}

func TestAddRoute_WithoutNewProxyEndpoint(t *testing.T) {
	resetProxy(t)
	AddRoute("r", "t", "c")
	if len(proxyEndpoint.RouteRule) != 1 {
		t.Fatalf("expected 1 route rule, got %d", len(proxyEndpoint.RouteRule))
	}
	rr := proxyEndpoint.RouteRule[0]
	if rr.Name != "r" || *rr.TargetEndpoint != "t" || *rr.Condition != "c" {
		t.Errorf("unexpected route rule %+v", rr)
	}
}
