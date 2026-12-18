// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/client"
)

// httpStepJSON is an sp:http step using Storage Parameter OAuth, as configured.
const httpStepJSON = `{
  "actionId": "sp:http",
  "type": "action",
  "nextStep": "end",
  "attributes": {
    "method": "get",
    "param_authenticationRef": "oauth",
    "param_oauth": {"mapping": {"auth_client_id": "clientId"}, "paramID": "param-1", "paramType": "1.4", "refID": "ref-1"},
    "param_header": {"mapping": {"auth_header_name": "headerName"}, "paramID": "", "paramType": "1.3"},
    "param_oauth_scopes": {"mapping": {"auth_scopes": "scopes"}, "paramID": "", "paramType": "3.1"}
  }
}`

// strippedHTTPStepJSON is the same step as returned by POST /workflows/v1.
const strippedHTTPStepJSON = `{
  "actionId": "sp:http",
  "type": "action",
  "nextStep": "end",
  "attributes": {
    "method": "get",
    "param_authenticationRef": "oauth",
    "param_oauth": {"mapping": {"auth_client_id": "clientId"}, "paramType": "1.4"},
    "param_header": {"mapping": {"auth_header_name": "headerName"}, "paramType": "1.3"},
    "param_oauth_scopes": {"mapping": {"auth_scopes": "scopes"}, "paramType": "3.1"}
  }
}`

func mustDecode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return m
}

// loopStep wraps an inner step in an sp:loop, the way the Workflow Builder stores it.
func loopStep(t *testing.T, inner string) map[string]any {
	t.Helper()
	return map[string]any{
		"actionId": "sp:loop",
		"type":     "action",
		"attributes": map[string]any{
			"input": "$.trigger.items",
			"start": "HTTP Inner",
			"steps": map[string]any{
				"HTTP Inner": mustDecode(t, inner),
				"Inner End":  map[string]any{"type": "success"},
			},
		},
	}
}

func definitionWith(t *testing.T, step string, loopInner string) *client.WorkflowDefinitionAPI {
	t.Helper()
	return &client.WorkflowDefinitionAPI{
		Start: "HTTP",
		Steps: map[string]any{
			"HTTP": mustDecode(t, step),
			"Loop": loopStep(t, loopInner),
			"end":  map[string]any{"type": "success"},
		},
	}
}

func TestFindStrippedAuthRefs_TopLevelAndLoop(t *testing.T) {
	t.Parallel()

	sent := definitionWith(t, httpStepJSON, httpStepJSON)
	got := definitionWith(t, strippedHTTPStepJSON, strippedHTTPStepJSON)

	refs := findStrippedAuthRefs(got, sent)
	// Per step: paramID + refID on param_oauth, empty paramID on header and scopes.
	if len(refs) != 8 {
		t.Fatalf("expected 8 stripped refs (4 per step), got %d: %+v", len(refs), refs)
	}
	if !hasNonEmptyStrippedAuthRef(refs) {
		t.Error("expected a non-empty stripped ref")
	}
	if steps := nonEmptyStrippedSteps(refs); !reflect.DeepEqual(steps, []string{"HTTP", "Loop"}) {
		t.Errorf("expected HTTP and Loop to lose non-empty refs, got %v", steps)
	}
	// find must not modify the response.
	if !reflect.DeepEqual(got, definitionWith(t, strippedHTTPStepJSON, strippedHTTPStepJSON)) {
		t.Error("findStrippedAuthRefs modified the response")
	}
}

func TestRestoreStrippedAuthRefs_RestoresTopLevelAndLoop(t *testing.T) {
	t.Parallel()

	sent := definitionWith(t, httpStepJSON, httpStepJSON)
	got := definitionWith(t, strippedHTTPStepJSON, strippedHTTPStepJSON)

	restoreStrippedAuthRefs(got, sent)

	if !reflect.DeepEqual(got, sent) {
		gotJSON, _ := json.Marshal(got)
		sentJSON, _ := json.Marshal(sent)
		t.Errorf("restored definition differs from sent one\n got: %s\nsent: %s", gotJSON, sentJSON)
	}
}

func TestRestoreStrippedAuthRefs_OnlyEmptyParamIDDropped(t *testing.T) {
	t.Parallel()

	// After a PUT, ISC keeps paramID/refID on param_oauth but drops paramID = "".
	keptOAuth := mustDecode(t, httpStepJSON)
	attrs, ok := keptOAuth["attributes"].(map[string]any)
	if !ok {
		t.Fatal("attributes is not an object")
	}
	for _, block := range []string{"param_header", "param_oauth_scopes"} {
		b, ok := attrs[block].(map[string]any)
		if !ok {
			t.Fatalf("%s is not an object", block)
		}
		delete(b, "paramID")
	}
	got := &client.WorkflowDefinitionAPI{Start: "HTTP", Steps: map[string]any{"HTTP": keptOAuth}}
	sent := &client.WorkflowDefinitionAPI{Start: "HTTP", Steps: map[string]any{"HTTP": mustDecode(t, httpStepJSON)}}

	refs := restoreStrippedAuthRefs(got, sent)
	if len(refs) != 2 {
		t.Fatalf("expected 2 restored empty paramIDs, got %+v", refs)
	}
	if hasNonEmptyStrippedAuthRef(refs) {
		t.Error("an empty paramID must not count as a non-empty stripped ref")
	}
	if !reflect.DeepEqual(got, sent) {
		t.Error("expected the empty paramIDs to be restored")
	}
}

func TestRestoreStrippedAuthRefs_KeepsServerValue(t *testing.T) {
	t.Parallel()

	// A refID the server returns (e.g. a minted one) is real drift: never overwrite it.
	got := &client.WorkflowDefinitionAPI{Steps: map[string]any{
		"HTTP": map[string]any{"attributes": map[string]any{
			"param_oauth": map[string]any{"paramID": "param-1", "refID": "minted"},
		}},
	}}
	sent := &client.WorkflowDefinitionAPI{Steps: map[string]any{
		"HTTP": map[string]any{"attributes": map[string]any{
			"param_oauth": map[string]any{"paramID": "param-1", "refID": "ref-1"},
		}},
	}}

	if refs := restoreStrippedAuthRefs(got, sent); len(refs) != 0 {
		t.Fatalf("expected nothing restored, got %+v", refs)
	}
	steps, ok := got.Steps["HTTP"].(map[string]any)
	if !ok {
		t.Fatal("step is not an object")
	}
	a, ok := steps["attributes"].(map[string]any)
	if !ok {
		t.Fatal("attributes is not an object")
	}
	o, ok := a["param_oauth"].(map[string]any)
	if !ok {
		t.Fatal("param_oauth is not an object")
	}
	if o["refID"] != "minted" {
		t.Errorf("expected the server refID to be kept, got %v", o["refID"])
	}
}

func TestRestoreStrippedAuthRefs_IgnoresUnrelatedKeysAndMissingSteps(t *testing.T) {
	t.Parallel()

	got := &client.WorkflowDefinitionAPI{Steps: map[string]any{
		"A": map[string]any{"attributes": map[string]any{"other": "x"}},
	}}
	sent := &client.WorkflowDefinitionAPI{Steps: map[string]any{
		"A": map[string]any{"attributes": map[string]any{"other": "x", "removedByServer": "y"}},
		"B": map[string]any{"attributes": map[string]any{"paramID": "p"}}, // absent from response
	}}

	if refs := restoreStrippedAuthRefs(got, sent); len(refs) != 0 {
		t.Fatalf("expected nothing restored, got %+v", refs)
	}
	if _, ok := got.Steps["B"]; ok {
		t.Error("a step missing from the response must not be added")
	}

	if refs := restoreStrippedAuthRefs(nil, sent); refs != nil {
		t.Error("nil response must be a no-op")
	}
	if refs := restoreStrippedAuthRefs(got, nil); refs != nil {
		t.Error("nil sent definition must be a no-op")
	}
}

func TestReapplyCreatedDefinition_SendsConfiguredDefinition(t *testing.T) {
	t.Parallel()

	updater := &fakeWorkflowUpdater{}
	created := &client.WorkflowAPI{
		ID: "wf-1", Name: "Repro", Enabled: boolPtr(false),
		Created:    "2026-12-18T10:00:00Z",
		Definition: definitionWith(t, strippedHTTPStepJSON, strippedHTTPStepJSON),
	}
	configured := definitionWith(t, httpStepJSON, httpStepJSON)

	got, err := reapplyCreatedDefinition(context.Background(), updater, created, configured)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updater.calls != 1 || updater.gotID != "wf-1" {
		t.Fatalf("expected one update for wf-1, got %d calls for %q", updater.calls, updater.gotID)
	}
	if updater.gotBody.Definition != configured {
		t.Error("expected the PUT to carry the configured definition")
	}
	if updater.gotBody.Enabled == nil || *updater.gotBody.Enabled {
		t.Error("expected the workflow to stay disabled")
	}
	if updater.gotBody.ID != "" || updater.gotBody.Created != "" {
		t.Error("expected server-owned fields to stay out of the PUT body")
	}
	if len(findStrippedAuthRefs(got.Definition, configured)) != 0 {
		t.Error("expected the re-applied definition to carry every auth ref")
	}
}

func TestReapplyCreatedDefinition_Errors(t *testing.T) {
	t.Parallel()

	if _, err := reapplyCreatedDefinition(context.Background(), &fakeWorkflowUpdater{}, nil, nil); err == nil {
		t.Error("expected an error for a nil created workflow")
	}

	updater := &fakeWorkflowUpdater{err: errors.New("boom")}
	if _, err := reapplyCreatedDefinition(context.Background(), updater, &client.WorkflowAPI{ID: "wf-1"}, nil); err == nil {
		t.Error("expected the update error to be returned")
	}
}
