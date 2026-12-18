// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package workflow

import (
	"sort"
	"strings"

	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/client"
)

// httpAuthRefKeys are the Storage Parameter reference keys of an sp:http step's
// auth blocks (param_oauth, param_header, param_oauth_scopes, ...). SailPoint
// does not store them as sent (#221):
//   - refID is server-owned: ISC mints its own per workflow on create, so the
//     configured value (often copied from another workflow) comes back different;
//   - POST /workflows/v1 can strip paramID and refID, and writes drop an empty
//     paramID ("").
//
// The provider keeps what was sent in state when a key is absent from the API
// response and, for refID, also when the value differs. The walk is recursive,
// so steps nested inside an sp:loop (attributes.steps) are covered. A different
// paramID is real drift (another credential) and is left as returned.
var httpAuthRefKeys = []string{"paramID", "refID"}

// serverOwnedAuthKey is the auth reference key whose value ISC owns.
const serverOwnedAuthKey = "refID"

// strippedAuthRef describes one auth reference that was sent but is absent
// from the API response, or (refID only) came back with another value.
type strippedAuthRef struct {
	Step     string // step label; a step nested in an sp:loop reads "Loop > Inner"
	Key      string // paramID or refID
	NonEmpty bool   // the sent value was a non-empty string
	Absent   bool   // the key is missing from the response (false: refID re-minted)
}

// restoreStrippedAuthRefs copies back into got every auth reference that sent
// has and got lacks, plus every refID that got holds with another value, and
// returns what it restored.
func restoreStrippedAuthRefs(got, sent *client.WorkflowDefinitionAPI) []strippedAuthRef {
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
		walkAuthNode(gotStep, sent.Steps[name], []string{name}, func(step []string, key string, val any, absent bool) {
			s, isString := val.(string)
			out = append(out, strippedAuthRef{Step: strings.Join(step, " > "), Key: key, NonEmpty: !isString || s != "", Absent: absent})
		})
	}
	return out
}

// walkAuthNode walks got and sent in parallel. In every object present on both
// sides, it reports and restores each auth reference key that sent
// has and got lacks, or, for refID, holds with another value. It then recurses
// into the keys both sides share. Arrays are matched index by index. step is
// the chain of step names leading to the current node (entries under a nested
// "steps" object are sub-steps of an sp:loop).
func walkAuthNode(got, sent any, step []string, report func(step []string, key string, val any, absent bool)) {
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
			gotVal, inGot := g[key]
			if inGot && (key != serverOwnedAuthKey || gotVal == val) {
				continue
			}
			report(step, key, val, !inGot)
			g[key] = val
		}
		for key, sv := range s {
			gv, ok := g[key]
			if !ok {
				continue
			}
			if key == "steps" {
				walkSubSteps(gv, sv, step, report)
				continue
			}
			walkAuthNode(gv, sv, step, report)
		}
	case []any:
		g, ok := got.([]any)
		if !ok {
			return
		}
		for i := range s {
			if i < len(g) {
				walkAuthNode(g[i], s[i], step, report)
			}
		}
	}
}

// walkSubSteps walks a nested "steps" object (an sp:loop body), extending the
// step chain with each sub-step name.
func walkSubSteps(got, sent any, step []string, report func(step []string, key string, val any, absent bool)) {
	s, ok := sent.(map[string]any)
	if !ok {
		walkAuthNode(got, sent, step, report)
		return
	}
	g, ok := got.(map[string]any)
	if !ok {
		return
	}
	for name, sv := range s {
		if gv, ok := g[name]; ok {
			sub := append(append([]string{}, step...), name)
			walkAuthNode(gv, sv, sub, report)
		}
	}
}

// nonEmptyStrippedSteps returns the sorted, de-duplicated step names whose
// non-empty auth reference was removed by the API.
func nonEmptyStrippedSteps(refs []strippedAuthRef) []string {
	seen := map[string]bool{}
	var steps []string
	for _, r := range refs {
		if r.NonEmpty && r.Absent && !seen[r.Step] {
			seen[r.Step] = true
			steps = append(steps, r.Step)
		}
	}
	sort.Strings(steps)
	return steps
}

// carryServerRefIDs copies the refIDs ISC currently holds into an outgoing
// definition, so an update never replaces the refID ISC minted for this
// workflow with the configured one (a PUT stores any refID as-is, and a foreign
// one fails at run time with "failed to fetch SPS values"). A refID is carried
// only where the auth block points at the same paramID on both sides; when the
// configuration switches credential, the configured refID is sent.
func carryServerRefIDs(outgoing, current *client.WorkflowDefinitionAPI) {
	if outgoing == nil || current == nil || outgoing.Steps == nil || current.Steps == nil {
		return
	}
	for name, step := range outgoing.Steps {
		if cur, ok := current.Steps[name]; ok {
			carryRefIDNode(step, cur)
		}
	}
}

func carryRefIDNode(out, cur any) {
	switch o := out.(type) {
	case map[string]any:
		c, ok := cur.(map[string]any)
		if !ok {
			return
		}
		if curRef, ok := c[serverOwnedAuthKey]; ok {
			if _, outHas := o[serverOwnedAuthKey]; outHas && o["paramID"] == c["paramID"] {
				o[serverOwnedAuthKey] = curRef
			}
		}
		for key, ov := range o {
			if cv, ok := c[key]; ok {
				carryRefIDNode(ov, cv)
			}
		}
	case []any:
		c, ok := cur.([]any)
		if !ok {
			return
		}
		for i := range o {
			if i < len(c) {
				carryRefIDNode(o[i], c[i])
			}
		}
	}
}
