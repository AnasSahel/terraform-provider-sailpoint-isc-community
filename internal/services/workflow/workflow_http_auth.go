// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package workflow

import (
	"context"
	"errors"
	"sort"

	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/client"
)

// httpAuthRefKeys are the Storage Parameter reference keys of an sp:http step's
// auth blocks (param_oauth, param_header, param_oauth_scopes, ...). The
// SailPoint API drops them from what it returns in some cases (#221):
//   - on POST /workflows/v1 it strips paramID and refID, even non-empty ones;
//   - on any write it drops an empty paramID ("").
//
// The provider treats "key absent in the API response" as "keep what was sent",
// at any depth, so steps nested inside an sp:loop (attributes.steps) are covered.
// A value the API returns, even a different one, is never overwritten: that is
// real drift, handled by ignore_json_changes.
var httpAuthRefKeys = []string{"paramID", "refID"}

// strippedAuthRef describes one auth reference that was sent but is absent
// from the API response.
type strippedAuthRef struct {
	Step     string // top-level step name
	Key      string // paramID or refID
	NonEmpty bool   // the sent value was a non-empty string
}

// findStrippedAuthRefs lists the auth references present in sent but absent in
// got, step by step. It does not modify anything.
func findStrippedAuthRefs(got, sent *client.WorkflowDefinitionAPI) []strippedAuthRef {
	return walkStrippedAuthRefs(got, sent, false)
}

// restoreStrippedAuthRefs copies back into got every auth reference that is
// present in sent but absent in got, and returns what it restored.
func restoreStrippedAuthRefs(got, sent *client.WorkflowDefinitionAPI) []strippedAuthRef {
	return walkStrippedAuthRefs(got, sent, true)
}

func walkStrippedAuthRefs(got, sent *client.WorkflowDefinitionAPI, restore bool) []strippedAuthRef {
	if got == nil || sent == nil || got.Steps == nil || sent.Steps == nil {
		return nil
	}

	names := make([]string, 0, len(sent.Steps))
	for name := range sent.Steps {
		names = append(names, name)
	}
	sort.Strings(names)

	var out []strippedAuthRef
	for _, name := range names {
		gotStep, ok := got.Steps[name]
		if !ok {
			continue
		}
		walkAuthNode(gotStep, sent.Steps[name], restore, func(key string, val any) {
			s, isString := val.(string)
			out = append(out, strippedAuthRef{Step: name, Key: key, NonEmpty: !isString || s != ""})
		})
	}
	return out
}

// walkAuthNode walks got and sent in parallel. In every object present on both
// sides, it reports (and optionally restores) each auth reference key that sent
// has and got lacks, then recurses into the keys both sides share. Arrays are
// matched index by index.
func walkAuthNode(got, sent any, restore bool, report func(key string, val any)) {
	switch s := sent.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return
		}
		for _, key := range httpAuthRefKeys {
			val, inSent := s[key]
			if !inSent {
				continue
			}
			if _, inGot := g[key]; inGot {
				continue
			}
			report(key, val)
			if restore {
				g[key] = val
			}
		}
		for key, sv := range s {
			if gv, ok := g[key]; ok {
				walkAuthNode(gv, sv, restore, report)
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok {
			return
		}
		for i := range s {
			if i < len(g) {
				walkAuthNode(g[i], s[i], restore, report)
			}
		}
	}
}

// hasNonEmptyStrippedAuthRef reports whether any stripped reference carried a
// real value (as opposed to an empty paramID, which the API drops harmlessly).
func hasNonEmptyStrippedAuthRef(refs []strippedAuthRef) bool {
	for _, r := range refs {
		if r.NonEmpty {
			return true
		}
	}
	return false
}

// nonEmptyStrippedSteps returns the sorted, de-duplicated step names that lost
// a non-empty auth reference.
func nonEmptyStrippedSteps(refs []strippedAuthRef) []string {
	seen := map[string]bool{}
	var steps []string
	for _, r := range refs {
		if r.NonEmpty && !seen[r.Step] {
			seen[r.Step] = true
			steps = append(steps, r.Step)
		}
	}
	sort.Strings(steps)
	return steps
}

// reapplyCreatedDefinition sends the configured definition again with a full
// update (PUT) right after create. POST /workflows/v1 strips the Storage
// Parameter references of sp:http steps, while PUT keeps them (#221). The
// workflow stays disabled here; enableCreatedWorkflow runs afterwards if needed.
func reapplyCreatedDefinition(ctx context.Context, updater workflowUpdater, created *client.WorkflowAPI, definition *client.WorkflowDefinitionAPI) (*client.WorkflowAPI, error) {
	if created == nil {
		return nil, errors.New("created workflow is nil")
	}

	body := client.WorkflowAPI{
		Name:        created.Name,
		Owner:       created.Owner,
		Description: created.Description,
		Definition:  definition,
		Trigger:     created.Trigger,
		Enabled:     created.Enabled,
	}

	updated, err := updater.UpdateWorkflow(ctx, created.ID, &body)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, errors.New("received nil response from SailPoint API")
	}
	return updated, nil
}
