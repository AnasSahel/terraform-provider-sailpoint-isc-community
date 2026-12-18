// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package workflow

import (
	"encoding/json"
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

func TestRestoreStrippedAuthRefs_RestoresTopLevelAndLoop(t *testing.T) {
	t.Parallel()

	sent := definitionWith(t, httpStepJSON, httpStepJSON)
	got := definitionWith(t, strippedHTTPStepJSON, strippedHTTPStepJSON)

	refs := restoreStrippedAuthRefs(got, sent)
	if len(refs) != 8 {
		t.Errorf("expected 8 restored refs (4 per step), got %d", len(refs))
	}
	if steps := nonEmptyStrippedSteps(refs); !reflect.DeepEqual(steps, []string{"HTTP", "Loop > HTTP Inner"}) {
		t.Errorf("expected HTTP and the loop sub-step to be reported, got %v", steps)
	}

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
	if steps := nonEmptyStrippedSteps(refs); len(steps) != 0 {
		t.Errorf("an empty paramID must not be reported, got %v", steps)
	}
	if !reflect.DeepEqual(got, sent) {
		t.Error("expected the empty paramIDs to be restored")
	}
}

// mintedHTTPStepJSON is the top-level step as ISC stores it: paramID kept, refID re-minted.
const mintedHTTPStepJSON = `{
  "actionId": "sp:http",
  "type": "action",
  "nextStep": "end",
  "attributes": {
    "method": "get",
    "param_authenticationRef": "oauth",
    "param_oauth": {"mapping": {"auth_client_id": "clientId"}, "paramID": "param-1", "paramType": "1.4", "refID": "minted-1"},
    "param_header": {"mapping": {"auth_header_name": "headerName"}, "paramType": "1.3"},
    "param_oauth_scopes": {"mapping": {"auth_scopes": "scopes"}, "paramType": "3.1"}
  }
}`

func authBlock(t *testing.T, def *client.WorkflowDefinitionAPI, path ...string) map[string]any {
	t.Helper()
	var node any = def.Steps
	for _, key := range path {
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("%q: parent is not an object", key)
		}
		node = m[key]
	}
	m, ok := node.(map[string]any)
	if !ok {
		t.Fatalf("%v is not an object", path)
	}
	return m
}

// The sandbox case of #221: top-level refID re-minted, loop step stripped of both refs.
func TestRestoreStrippedAuthRefs_SandboxCase(t *testing.T) {
	t.Parallel()

	sent := definitionWith(t, httpStepJSON, httpStepJSON)
	got := definitionWith(t, mintedHTTPStepJSON, strippedHTTPStepJSON)

	refs := restoreStrippedAuthRefs(got, sent)

	if !reflect.DeepEqual(got, sent) {
		gotJSON, _ := json.Marshal(got)
		t.Fatalf("expected state to match the configuration, got %s", gotJSON)
	}
	// Only the loop sub-step lost a real value; the re-minted refID is not a warning.
	if steps := nonEmptyStrippedSteps(refs); !reflect.DeepEqual(steps, []string{"Loop > HTTP Inner"}) {
		t.Errorf("expected only the loop sub-step to be reported, got %v", steps)
	}
}

func TestRestoreStrippedAuthRefs_DifferentParamIDIsDrift(t *testing.T) {
	t.Parallel()

	// A different paramID means another credential: real drift, keep the server value.
	got := &client.WorkflowDefinitionAPI{Steps: map[string]any{
		"HTTP": map[string]any{"attributes": map[string]any{
			"param_oauth": map[string]any{"paramID": "param-2", "refID": "ref-1"},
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
	if o := authBlock(t, got, "HTTP", "attributes", "param_oauth"); o["paramID"] != "param-2" {
		t.Errorf("expected the server paramID to be kept, got %v", o["paramID"])
	}
}

func TestCarryServerRefIDs(t *testing.T) {
	t.Parallel()

	current := definitionWith(t, mintedHTTPStepJSON, mintedHTTPStepJSON)
	outgoing := definitionWith(t, httpStepJSON, httpStepJSON)

	carryServerRefIDs(outgoing, current)

	for _, path := range [][]string{
		{"HTTP", "attributes", "param_oauth"},
		{"Loop", "attributes", "steps", "HTTP Inner", "attributes", "param_oauth"},
	} {
		if o := authBlock(t, outgoing, path...); o["refID"] != "minted-1" {
			t.Errorf("%v: expected the refID ISC holds, got %v", path, o["refID"])
		}
	}
}

func TestCarryServerRefIDs_KeepsConfiguredWhenCredentialChangesOrRefMissing(t *testing.T) {
	t.Parallel()

	current := &client.WorkflowDefinitionAPI{Steps: map[string]any{
		"A": map[string]any{"attributes": map[string]any{"param_oauth": map[string]any{"paramID": "old", "refID": "minted"}}},
		"B": map[string]any{"attributes": map[string]any{"param_oauth": map[string]any{"paramType": "1.4"}}},
	}}
	outgoing := &client.WorkflowDefinitionAPI{Steps: map[string]any{
		"A": map[string]any{"attributes": map[string]any{"param_oauth": map[string]any{"paramID": "new", "refID": "ref-1"}}},
		"B": map[string]any{"attributes": map[string]any{"param_oauth": map[string]any{"paramID": "p", "refID": "ref-2"}}},
	}}

	carryServerRefIDs(outgoing, current)

	if o := authBlock(t, outgoing, "A", "attributes", "param_oauth"); o["refID"] != "ref-1" {
		t.Errorf("credential changed: expected the configured refID, got %v", o["refID"])
	}
	if o := authBlock(t, outgoing, "B", "attributes", "param_oauth"); o["refID"] != "ref-2" {
		t.Errorf("no refID in ISC: expected the configured refID, got %v", o["refID"])
	}
	carryServerRefIDs(nil, current) // must not panic
	carryServerRefIDs(outgoing, nil)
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

// The second sandbox case of #221: POST stripped the top-level step, the loop kept its refs.
func TestRestoreStrippedAuthRefs_ReportsTopLevelOnly(t *testing.T) {
	t.Parallel()

	sent := definitionWith(t, httpStepJSON, httpStepJSON)
	got := definitionWith(t, strippedHTTPStepJSON, httpStepJSON)

	refs := restoreStrippedAuthRefs(got, sent)
	if steps := nonEmptyStrippedSteps(refs); !reflect.DeepEqual(steps, []string{"HTTP"}) {
		t.Errorf("expected only HTTP to be reported, got %v", steps)
	}
	if !reflect.DeepEqual(got, sent) {
		t.Error("expected state to match the configuration")
	}
}
