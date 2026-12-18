// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package source_correlation_config

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func mustSchemaAndType(t *testing.T) (resource.SchemaResponse, tftypes.Object, tftypes.Object) {
	t.Helper()
	ctx := context.Background()
	var resp resource.SchemaResponse
	NewSourceCorrelationConfigResource().Schema(ctx, resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	objType, ok := resp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatalf("schema type is not an object")
	}
	listType, ok := objType.AttributeTypes["attribute_assignments"].(tftypes.List)
	if !ok {
		t.Fatalf("attribute_assignments is not a list")
	}
	elemType, ok := listType.ElementType.(tftypes.Object)
	if !ok {
		t.Fatalf("attribute_assignments element is not an object")
	}
	return resp, objType, elemType
}

// assignment builds one attribute_assignments element; fields not given take fill.
func assignment(elemType tftypes.Object, vals map[string]tftypes.Value, fill any) tftypes.Value {
	all := map[string]tftypes.Value{}
	for name, typ := range elemType.AttributeTypes {
		if v, ok := vals[name]; ok {
			all[name] = v
		} else {
			all[name] = tftypes.NewValue(typ, fill)
		}
	}
	return tftypes.NewValue(elemType, all)
}

func str(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }
func boolean(b bool) tftypes.Value {
	return tftypes.NewValue(tftypes.Bool, b)
}
func unknownString() tftypes.Value { return tftypes.NewValue(tftypes.String, tftypes.UnknownValue) }

func config(objType, elemType tftypes.Object, name tftypes.Value, elems ...tftypes.Value) tftypes.Value {
	return tftypes.NewValue(objType, map[string]tftypes.Value{
		"id":                    str("src-1"),
		"source_id":             str("src-1"),
		"name":                  name,
		"attribute_assignments": tftypes.NewValue(tftypes.List{ElementType: elemType}, elems),
	})
}

func runModifyPlan(t *testing.T, state, plan tftypes.Value) sourceCorrelationConfigModel {
	t.Helper()
	sch, _, _ := mustSchemaAndType(t)
	r, ok := NewSourceCorrelationConfigResource().(resource.ResourceWithModifyPlan)
	if !ok {
		t.Fatalf("resource does not implement ModifyPlan")
	}
	planTF := tfsdk.Plan{Schema: sch.Schema, Raw: plan}
	resp := resource.ModifyPlanResponse{Plan: planTF}
	r.ModifyPlan(context.Background(), resource.ModifyPlanRequest{
		State: tfsdk.State{Schema: sch.Schema, Raw: state},
		Plan:  planTF,
	}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("ModifyPlan diagnostics: %v", resp.Diagnostics)
	}
	var got sourceCorrelationConfigModel
	resp.Diagnostics.Append(resp.Plan.Get(context.Background(), &got)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("reading plan: %v", resp.Diagnostics)
	}
	return got
}

// ---------------------------------------------------------------------------
// Schema
// ---------------------------------------------------------------------------

func TestSchema_ServerResolvedFieldsHaveNoPlanModifiers(t *testing.T) {
	// UseStateForUnknown copies a null prior value into the plan, which is the
	// root cause of #221 bug 1. ModifyPlan handles these fields instead.
	sch, _, _ := mustSchemaAndType(t)
	name, ok := sch.Schema.Attributes["name"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("name is not a string attribute")
	}
	if len(name.PlanModifiers) != 0 {
		t.Errorf("name: want no plan modifiers, got %d", len(name.PlanModifiers))
	}
	list, ok := sch.Schema.Attributes["attribute_assignments"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("attribute_assignments is not a list nested attribute")
	}
	for _, field := range []string{"operation", "match_mode"} {
		a, ok := list.NestedObject.Attributes[field].(schema.StringAttribute)
		if !ok || len(a.PlanModifiers) != 0 || !a.Optional || !a.Computed {
			t.Errorf("%s: want optional+computed without plan modifiers", field)
		}
	}
	for _, field := range []string{"complex", "ignore_case"} {
		a, ok := list.NestedObject.Attributes[field].(schema.BoolAttribute)
		if !ok || len(a.PlanModifiers) != 0 || !a.Optional || !a.Computed {
			t.Errorf("%s: want optional+computed without plan modifiers", field)
		}
	}
}

// ---------------------------------------------------------------------------
// ModifyPlan
// ---------------------------------------------------------------------------

// The #221 scenario: import a config whose GET omits name and the flags, then
// change the rule. The plan must say "known after apply", not null.
func TestModifyPlan_NullStateStaysUnknown(t *testing.T) {
	_, objType, elemType := mustSchemaAndType(t)
	state := config(objType, elemType, tftypes.NewValue(tftypes.String, nil),
		assignment(elemType, map[string]tftypes.Value{"property": str("mail"), "value": str("email")}, nil),
	)
	plan := config(objType, elemType, unknownString(),
		assignment(elemType, map[string]tftypes.Value{
			"property": str("sAMAccountName"), "value": str("uid"), "operation": str("EQ"),
			"filter_string": tftypes.NewValue(tftypes.String, nil),
		}, tftypes.UnknownValue),
	)

	got := runModifyPlan(t, state, plan)

	if !got.Name.IsUnknown() {
		t.Errorf("name: want unknown, got %s", got.Name)
	}
	a := got.AttributeAssignments[0]
	if !a.Complex.IsUnknown() {
		t.Errorf("complex: want unknown, got %s", a.Complex)
	}
	if !a.IgnoreCase.IsUnknown() || !a.MatchMode.IsUnknown() {
		t.Errorf("ignore_case/match_mode: want unknown, got %s / %s", a.IgnoreCase, a.MatchMode)
	}
	if !a.Operation.Equal(types.StringValue("EQ")) {
		t.Errorf("operation: configured value must be kept, got %s", a.Operation)
	}
}

// Known prior values carry over, matched by property and value even when the
// rules move in the list.
func TestModifyPlan_KnownStateMatchedByRule(t *testing.T) {
	_, objType, elemType := mustSchemaAndType(t)
	state := config(objType, elemType, str("AD Account Correlation Config"),
		assignment(elemType, map[string]tftypes.Value{
			"property": str("mail"), "value": str("email"), "operation": str("EQ"),
			"complex": boolean(false), "ignore_case": boolean(true), "match_mode": str("EXACT"),
		}, nil),
	)
	plan := config(objType, elemType, unknownString(),
		// new rule inserted first: must not inherit mail/email's flags
		assignment(elemType, map[string]tftypes.Value{
			"property": str("sAMAccountName"), "value": str("uid"),
			"filter_string": tftypes.NewValue(tftypes.String, nil),
		}, tftypes.UnknownValue),
		assignment(elemType, map[string]tftypes.Value{
			"property": str("mail"), "value": str("email"),
			"filter_string": tftypes.NewValue(tftypes.String, nil),
		}, tftypes.UnknownValue),
	)

	got := runModifyPlan(t, state, plan)

	if !got.Name.Equal(types.StringValue("AD Account Correlation Config")) {
		t.Errorf("name: want state value, got %s", got.Name)
	}
	first := got.AttributeAssignments[0]
	if !first.IgnoreCase.IsUnknown() || !first.Complex.IsUnknown() {
		t.Errorf("new rule must stay unknown, got ignore_case=%s complex=%s", first.IgnoreCase, first.Complex)
	}
	second := got.AttributeAssignments[1]
	if !second.IgnoreCase.Equal(types.BoolValue(true)) || !second.Complex.Equal(types.BoolValue(false)) ||
		!second.MatchMode.Equal(types.StringValue("EXACT")) || !second.Operation.Equal(types.StringValue("EQ")) {
		t.Errorf("moved rule must keep its state values, got %+v", second)
	}
}

func TestModifyPlan_CreateLeavesPlanUntouched(t *testing.T) {
	_, objType, elemType := mustSchemaAndType(t)
	plan := config(objType, elemType, unknownString(),
		assignment(elemType, map[string]tftypes.Value{
			"property": str("mail"), "value": str("email"),
			"filter_string": tftypes.NewValue(tftypes.String, nil),
		}, tftypes.UnknownValue),
	)
	got := runModifyPlan(t, tftypes.NewValue(objType, nil), plan)
	if !got.Name.IsUnknown() || !got.AttributeAssignments[0].Complex.IsUnknown() {
		t.Errorf("create: computed values must stay unknown")
	}
}
