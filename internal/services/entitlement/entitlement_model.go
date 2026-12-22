// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package entitlement

import (
	"context"

	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/client"
	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// entitlementModel represents the Terraform state for an Entitlement resource.
type entitlementModel struct {
	ID                      types.String `tfsdk:"id"`
	Name                    types.String `tfsdk:"name"`
	Description             types.String `tfsdk:"description"`
	Attribute               types.String `tfsdk:"attribute"`
	Value                   types.String `tfsdk:"value"`
	SourceSchemaObjectType  types.String `tfsdk:"source_schema_object_type"`
	Privileged              types.Bool   `tfsdk:"privileged"`
	PrivilegeLevel          types.String `tfsdk:"privilege_level"`
	EffectivePrivilegeLevel types.String `tfsdk:"effective_privilege_level"`
	Tags                    types.Set    `tfsdk:"tags"`
	CloudGoverned           types.Bool   `tfsdk:"cloud_governed"`
	Requestable             types.Bool   `tfsdk:"requestable"`
	Owner                   types.Object `tfsdk:"owner"`
	Source                  types.Object `tfsdk:"source"`
	Segments                types.Set    `tfsdk:"segments"`
	ManuallyUpdatedFields   types.Map    `tfsdk:"manually_updated_fields"`
	Created                 types.String `tfsdk:"created"`
	Modified                types.String `tfsdk:"modified"`
}

// FromAPI maps the API response into the Terraform state.
func (m *entitlementModel) FromAPI(ctx context.Context, api *client.EntitlementAPI) diag.Diagnostics {
	var diagnostics diag.Diagnostics

	m.ID = types.StringValue(api.ID)
	m.Name = types.StringValue(api.Name)
	m.Description = common.StringOrNull(api.Description)
	m.Attribute = types.StringValue(api.Attribute)
	m.Value = types.StringValue(api.Value)
	m.SourceSchemaObjectType = types.StringValue(api.SourceSchemaObjectType)

	m.PrivilegeLevel = types.StringNull()
	m.EffectivePrivilegeLevel = types.StringNull()
	m.Privileged = types.BoolNull()
	if pl := api.PrivilegeLevel; pl != nil {
		m.PrivilegeLevel = common.StringOrNull(pl.Direct)
		m.EffectivePrivilegeLevel = common.StringOrNull(pl.Effective)
		// The deprecated boolean follows the direct level (the one Terraform
		// manages), falling back to the effective level when none is set.
		switch {
		case pl.Direct != nil && *pl.Direct != "":
			m.Privileged = types.BoolValue(privilegedFromLevel(*pl.Direct))
		case pl.Effective != nil && *pl.Effective != "":
			m.Privileged = types.BoolValue(privilegedFromLevel(*pl.Effective))
		}
	}
	m.CloudGoverned = boolPtrToTF(api.CloudGoverned)
	m.Requestable = boolPtrToTF(api.Requestable)

	if api.Created != nil {
		m.Created = types.StringValue(*api.Created)
	} else {
		m.Created = types.StringNull()
	}
	if api.Modified != nil {
		m.Modified = types.StringValue(*api.Modified)
	} else {
		m.Modified = types.StringNull()
	}

	owner, diags := objectRefFromAPI(ctx, api.Owner)
	diagnostics.Append(diags...)
	m.Owner = owner

	source, diags := objectRefFromAPI(ctx, api.Source)
	diagnostics.Append(diags...)
	m.Source = source

	if api.Segments != nil {
		segs, diags := types.SetValueFrom(ctx, types.StringType, api.Segments)
		diagnostics.Append(diags...)
		m.Segments = segs
	} else {
		m.Segments = types.SetNull(types.StringType)
	}

	if api.Tags != nil {
		tags, diags := types.SetValueFrom(ctx, types.StringType, api.Tags)
		diagnostics.Append(diags...)
		m.Tags = tags
	} else {
		m.Tags = types.SetNull(types.StringType)
	}

	if api.ManuallyUpdatedFields != nil {
		muf, diags := types.MapValueFrom(ctx, types.BoolType, api.ManuallyUpdatedFields)
		diagnostics.Append(diags...)
		m.ManuallyUpdatedFields = muf
	} else {
		m.ManuallyUpdatedFields = types.MapNull(types.BoolType)
	}

	return diagnostics
}

// ToPatchOperations compares the plan (m) against state and returns JSON Patch ops for changed fields.
// Only patchable fields are considered: name, description, requestable, privilege_level
// (or the deprecated privileged), owner, segments.
//
// Unknown plan values mean "not set in config, let the server decide" and never produce a patch.
// A remove patch is only emitted when the plan is explicitly null and the state still holds a value.
func (m *entitlementModel) ToPatchOperations(ctx context.Context, state *entitlementModel) ([]client.JSONPatchOperation, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	var ops []client.JSONPatchOperation

	if !m.Name.Equal(state.Name) && !m.Name.IsNull() && !m.Name.IsUnknown() {
		ops = append(ops, client.NewReplacePatch("/name", m.Name.ValueString()))
	}

	if !m.Description.IsUnknown() && !m.Description.Equal(state.Description) {
		if !m.Description.IsNull() {
			ops = append(ops, setPatch("/description", state.Description, m.Description.ValueString()))
		} else {
			ops = append(ops, client.NewRemovePatch("/description"))
		}
	}

	if !m.Requestable.Equal(state.Requestable) && !m.Requestable.IsNull() && !m.Requestable.IsUnknown() {
		ops = append(ops, client.NewReplacePatch("/requestable", m.Requestable.ValueBool()))
	}

	// The v1 API sets the level through /privilegeOverride/level. privilege_level
	// wins; the deprecated privileged only patches when privilege_level is not
	// planned, and maps true to HIGH and false to NONE.
	switch {
	case isKnown(m.PrivilegeLevel):
		if !m.PrivilegeLevel.Equal(state.PrivilegeLevel) {
			ops = append(ops, client.NewReplacePatch(privilegeOverridePath, m.PrivilegeLevel.ValueString()))
		}
	case !m.Privileged.IsNull() && !m.Privileged.IsUnknown() && !m.Privileged.Equal(state.Privileged):
		ops = append(ops, client.NewReplacePatch(privilegeOverridePath, levelFromPrivileged(m.Privileged.ValueBool())))
	}

	if !m.Owner.IsUnknown() {
		switch {
		case m.Owner.IsNull():
			if !state.Owner.IsNull() && !state.Owner.IsUnknown() {
				ops = append(ops, client.NewRemovePatch("/owner"))
			}
		default:
			var planOwner common.ObjectRefModel
			diagnostics.Append(m.Owner.As(ctx, &planOwner, basetypes.ObjectAsOptions{UnhandledUnknownAsEmpty: true})...)
			if ownerChanged(ctx, planOwner, state.Owner, &diagnostics) {
				ownerAPI, diags := common.NewObjectRefToAPIPtr(ctx, planOwner)
				diagnostics.Append(diags...)
				ops = append(ops, setPatch("/owner", state.Owner, ownerAPI))
			}
		}
	}

	if !m.Segments.IsUnknown() && !m.Segments.Equal(state.Segments) {
		if !m.Segments.IsNull() {
			var segs []string
			diagnostics.Append(m.Segments.ElementsAs(ctx, &segs, false)...)
			ops = append(ops, setPatch("/segments", state.Segments, segs))
		} else {
			ops = append(ops, client.NewRemovePatch("/segments"))
		}
	}

	return ops, diagnostics
}

// setPatch returns the operation that writes value to an optional field. The
// API answers 200 to a "replace" of a field the entitlement does not have and
// ignores it, so a field with no prior value is written with "add" (issue #227).
func setPatch(path string, prior attr.Value, value any) client.JSONPatchOperation {
	if prior.IsNull() || prior.IsUnknown() {
		return client.NewAddPatch(path, value)
	}
	return client.NewReplacePatch(path, value)
}

// ownerChanged reports whether the planned owner differs from the owner in state.
// Only type and id are compared: name is server-resolved and may be unknown in the plan.
func ownerChanged(ctx context.Context, plan common.ObjectRefModel, state types.Object, diagnostics *diag.Diagnostics) bool {
	if state.IsNull() || state.IsUnknown() {
		return true
	}
	var stateOwner common.ObjectRefModel
	diagnostics.Append(state.As(ctx, &stateOwner, basetypes.ObjectAsOptions{UnhandledUnknownAsEmpty: true})...)
	return !plan.Type.Equal(stateOwner.Type) || !plan.ID.Equal(stateOwner.ID)
}

// objectRefFromAPI converts an optional API object reference to a types.Object (nil → null).
func objectRefFromAPI(ctx context.Context, api *client.ObjectRefAPI) (types.Object, diag.Diagnostics) {
	if api == nil {
		return types.ObjectNull(common.ObjectRefObjectType.AttrTypes), nil
	}
	ref, diags := common.NewObjectRefFromAPI(ctx, *api)
	if diags.HasError() {
		return types.ObjectNull(common.ObjectRefObjectType.AttrTypes), diags
	}
	obj, objDiags := types.ObjectValueFrom(ctx, common.ObjectRefObjectType.AttrTypes, ref)
	diags.Append(objDiags...)
	return obj, diags
}

// privilegeOverridePath is the JSON Patch path that sets an entitlement's
// direct privilege level in the v1 API.
const privilegeOverridePath = "/privilegeOverride/level"

// privilegedFromLevel derives the deprecated boolean from a privilege level.
func privilegedFromLevel(level string) bool {
	return level != client.EntitlementPrivilegeLevelNone
}

// levelFromPrivileged maps the deprecated boolean onto a privilege level.
func levelFromPrivileged(privileged bool) string {
	if privileged {
		return client.EntitlementPrivilegeLevelHigh
	}
	return client.EntitlementPrivilegeLevelNone
}

func isKnown(v types.String) bool {
	return !v.IsNull() && !v.IsUnknown()
}

// boolPtrToTF converts *bool to types.Bool (nil → null).
func boolPtrToTF(b *bool) types.Bool {
	if b == nil {
		return types.BoolNull()
	}
	return types.BoolValue(*b)
}

// keepReadOnlyFromState copies the read-only attributes that the plan takes
// from state (UseStateForUnknown) back from prior after an update.
//
// The PATCH response does not always format or resolve these fields the way GET
// does, so taking it verbatim makes Terraform fail with "Provider produced
// inconsistent result after apply" (issue #221):
//   - `created` can carry more fractional digits (".50507Z" vs ".505Z");
//   - `source.name` can differ from the name GET returns.
//
// None of these can be changed through Terraform, and the plan already promised
// the prior values, so keeping them is exact. The next refresh reads them from
// GET as before. A field with no prior value keeps the PATCH value.
func (m *entitlementModel) keepReadOnlyFromState(prior *entitlementModel) {
	m.Created = keepPriorString(prior.Created, m.Created)
	m.Attribute = keepPriorString(prior.Attribute, m.Attribute)
	m.Value = keepPriorString(prior.Value, m.Value)
	m.SourceSchemaObjectType = keepPriorString(prior.SourceSchemaObjectType, m.SourceSchemaObjectType)
	if !prior.CloudGoverned.IsNull() && !prior.CloudGoverned.IsUnknown() {
		m.CloudGoverned = prior.CloudGoverned
	}
	if !prior.Source.IsNull() && !prior.Source.IsUnknown() {
		m.Source = prior.Source
	}
}

// keepPriorString returns prior when it holds a value, fresh otherwise.
func keepPriorString(prior, fresh types.String) types.String {
	if prior.IsNull() || prior.IsUnknown() || prior.ValueString() == "" {
		return fresh
	}
	return prior
}
