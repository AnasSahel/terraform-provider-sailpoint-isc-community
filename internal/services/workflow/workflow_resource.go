// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/client"
	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/common"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                   = &workflowResource{}
	_ resource.ResourceWithConfigure      = &workflowResource{}
	_ resource.ResourceWithImportState    = &workflowResource{}
	_ resource.ResourceWithUpgradeState   = &workflowResource{}
	_ resource.ResourceWithValidateConfig = &workflowResource{}
)

type workflowResource struct {
	client *client.Client
}

func NewWorkflowResource() resource.Resource {
	return &workflowResource{}
}

// Metadata implements resource.Resource.
func (r *workflowResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workflow"
}

// Configure implements resource.ResourceWithConfigure.
func (r *workflowResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := common.ConfigureClient(ctx, req.ProviderData, "workflow resource")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.client = c
}

// ValidateConfig implements resource.ResourceWithValidateConfig.
func (r *workflowResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config workflowModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if config.IgnoreJSONChanges.IsNull() || config.IgnoreJSONChanges.IsUnknown() {
		return
	}

	var paths []string
	resp.Diagnostics.Append(config.IgnoreJSONChanges.ElementsAs(ctx, &paths, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for _, p := range paths {
		if _, _, _, err := resolveIgnoreJSONPath(p); err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("ignore_json_changes"),
				"Invalid ignore_json_changes path",
				fmt.Sprintf("Path %q is not valid: %s", p, err.Error()),
			)
		}
	}
}

// Schema implements resource.Resource.
func (r *workflowResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// Version 2 replaces the opaque definition.steps JSON string with a
		// typed MapNestedAttribute (closes #141). Prior state is upgraded by
		// the v0→v2 and v1→v2 upgraders in workflow_state_upgrader.go.
		Version:             2,
		Description:         "Manages a SailPoint Workflow.",
		MarkdownDescription: "Manages a SailPoint Workflow. Workflows are custom automation scripts that respond to event triggers and perform a series of actions. The trigger is managed separately using the `sailpoint_workflow_trigger` resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The unique identifier of the workflow.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the workflow.",
				Required:            true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "The description of the workflow.",
				Optional:            true,
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the workflow is enabled. Defaults to `false`. " +
					"The SailPoint API always creates workflows disabled, so when `enabled = true` is declared " +
					"the provider creates the workflow and then enables it in the same apply.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
			"trigger": schema.StringAttribute{
				MarkdownDescription: "The trigger configuration as JSON. This is a computed field - use `sailpoint_workflow_trigger` resource to manage triggers.",
				Computed:            true,
				CustomType:          jsontypes.NormalizedType{},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"created": schema.StringAttribute{
				MarkdownDescription: "The date and time the workflow was created.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"modified": schema.StringAttribute{
				MarkdownDescription: "The date and time the workflow was last modified.",
				Computed:            true,
			},
			"creator": schema.SingleNestedAttribute{
				MarkdownDescription: "The identity who created the workflow.",
				Computed:            true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						MarkdownDescription: "The type of the creator (e.g., `IDENTITY`).",
						Computed:            true,
					},
					"id": schema.StringAttribute{
						MarkdownDescription: "The ID of the creator.",
						Computed:            true,
					},
					"name": schema.StringAttribute{
						MarkdownDescription: "The name of the creator.",
						Computed:            true,
					},
				},
			},
			"modified_by": schema.SingleNestedAttribute{
				MarkdownDescription: "The identity who last modified the workflow. ISC stamps it with the " +
					"calling identity on every write, so it is `(known after apply)` whenever the workflow changes.",
				Computed: true,
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						MarkdownDescription: "The type of the modifier (e.g., `IDENTITY`).",
						Computed:            true,
					},
					"id": schema.StringAttribute{
						MarkdownDescription: "The ID of the modifier.",
						Computed:            true,
					},
					"name": schema.StringAttribute{
						MarkdownDescription: "The name of the modifier.",
						Computed:            true,
					},
				},
			},
			"execution_count": schema.Int32Attribute{
				MarkdownDescription: "The number of times the workflow has been executed. Server-side live metric — refreshed on every read; do not assume stable across applies.",
				Computed:            true,
			},
			"failure_count": schema.Int32Attribute{
				MarkdownDescription: "The number of times the workflow has failed. Server-side live metric — refreshed on every read; do not assume stable across applies.",
				Computed:            true,
			},
			"owner": schema.SingleNestedAttribute{
				MarkdownDescription: "The owner of the workflow.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						MarkdownDescription: "The type of the owner (e.g., `IDENTITY`).",
						Required:            true,
					},
					"id": schema.StringAttribute{
						MarkdownDescription: "The ID of the owner.",
						Required:            true,
					},
					"name": schema.StringAttribute{
						MarkdownDescription: "The name of the owner. Resolved by the server from the owner ID.",
						Computed:            true,
					},
				},
			},
			"definition": schema.SingleNestedAttribute{
				MarkdownDescription: "The workflow definition containing the steps to execute. If not specified, the workflow will have no definition.",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"start": schema.StringAttribute{
						MarkdownDescription: "The name of the starting step.",
						Required:            true,
					},
					"steps": schema.MapNestedAttribute{
						MarkdownDescription: "Map of workflow steps keyed by step name. Each entry defines a step's type, action, and flow-control fields.",
						Required:            true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"type": schema.StringAttribute{
									MarkdownDescription: "Step discriminator (e.g. `action`, `choice`, `success`). Required.",
									Required:            true,
								},
								"action_id": schema.StringAttribute{
									MarkdownDescription: "SailPoint action identifier (e.g. `sp:send-email`). API field: `actionId`.",
									Optional:            true,
									Computed:            true,
									PlanModifiers: []planmodifier.String{
										stringplanmodifier.UseStateForUnknown(),
									},
								},
								"attributes": schema.StringAttribute{
									MarkdownDescription: "Action-specific attributes as a JSON object.",
									Optional:            true,
									Computed:            true,
									CustomType:          jsontypes.NormalizedType{},
									PlanModifiers: []planmodifier.String{
										stringplanmodifier.UseStateForUnknown(),
									},
								},
								"next_step": schema.StringAttribute{
									MarkdownDescription: "Name of the next step to execute. API field: `nextStep`.",
									Optional:            true,
									Computed:            true,
									PlanModifiers: []planmodifier.String{
										stringplanmodifier.UseStateForUnknown(),
									},
								},
								"display_name": schema.StringAttribute{
									MarkdownDescription: "Human-readable step label. API field: `displayName`.",
									Optional:            true,
									Computed:            true,
									PlanModifiers: []planmodifier.String{
										stringplanmodifier.UseStateForUnknown(),
									},
								},
								"version_number": schema.Int32Attribute{
									MarkdownDescription: "Step schema version. API field: `versionNumber`.",
									Optional:            true,
									Computed:            true,
									PlanModifiers: []planmodifier.Int32{
										int32planmodifier.UseStateForUnknown(),
									},
								},
								"catch": schema.StringAttribute{
									MarkdownDescription: "Error-catch configuration as a JSON object.",
									Optional:            true,
									Computed:            true,
									CustomType:          jsontypes.NormalizedType{},
									PlanModifiers: []planmodifier.String{
										stringplanmodifier.UseStateForUnknown(),
									},
								},
								"config": schema.StringAttribute{
									MarkdownDescription: "Catch-all JSON object for step keys not covered by the named attributes (e.g. `choiceList`, `defaultStep`).",
									Optional:            true,
									Computed:            true,
									CustomType:          jsontypes.NormalizedType{},
									PlanModifiers: []planmodifier.String{
										stringplanmodifier.UseStateForUnknown(),
									},
								},
							},
						},
					},
				},
			},
			"ignore_json_changes": schema.ListAttribute{
				MarkdownDescription: "Paths inside JSON step fields whose server-minted drift the practitioner chooses to ignore (analogous to `ignore_changes`, but reaching inside JSON-string attributes). Each entry has the form `definition.steps['<step name>'].<field>.<json-path>` where `<field>` is one of `attributes`, `config`, or `catch` and `<json-path>` is a dotted path inside that JSON object (e.g. `param_oauth.refID`).",
				Optional:            true,
				ElementType:         types.StringType,
			},
		},
	}
}

// Create implements resource.Resource.
func (r *workflowResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan workflowModel
	tflog.Debug(ctx, "Getting plan for workflow resource")
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Map resource model to API model
	tflog.Debug(ctx, "Mapping workflow resource model to API create request", map[string]any{
		"name": plan.Name.ValueString(),
	})
	apiCreateRequest, diags := plan.ToAPI(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The API refuses to create a workflow in an enabled state, so always POST it
	// disabled; enabled = true is applied right after with a follow-up update. (#175)
	disableForCreate(&apiCreateRequest)

	// Create the workflow via the API client
	tflog.Debug(ctx, "Creating workflow via SailPoint API", map[string]any{
		"name": plan.Name.ValueString(),
	})
	workflowAPIResponse, err := r.client.CreateWorkflow(ctx, &apiCreateRequest)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating SailPoint Workflow",
			fmt.Sprintf("Could not create SailPoint Workflow %q: %s", plan.Name.ValueString(), err.Error()),
		)
		tflog.Error(ctx, "Failed to create SailPoint Workflow", map[string]any{
			"name":  plan.Name.ValueString(),
			"error": err.Error(),
		})
		return
	}

	if workflowAPIResponse == nil {
		resp.Diagnostics.AddError(
			"Error Creating SailPoint Workflow",
			"Received nil response from SailPoint API",
		)
		return
	}

	// POST strips the Storage Parameter references (paramID/refID) of sp:http
	// steps, also inside loops. Send the definition again with a PUT, which keeps
	// them, so the workflow in ISC matches the configuration. (#221)
	if hasNonEmptyStrippedAuthRef(findStrippedAuthRefs(workflowAPIResponse.Definition, apiCreateRequest.Definition)) {
		tflog.Debug(ctx, "Re-applying workflow definition to restore sp:http auth references stripped on create", map[string]any{
			"id": workflowAPIResponse.ID,
		})
		reapplied, reapplyErr := reapplyCreatedDefinition(ctx, r.client, workflowAPIResponse, apiCreateRequest.Definition)
		if reapplyErr != nil {
			resp.Diagnostics.AddWarning(
				"Could Not Re-apply SailPoint Workflow Definition",
				fmt.Sprintf("Workflow %q was created, but re-sending its definition to restore the sp:http auth references failed: %s", workflowAPIResponse.ID, reapplyErr.Error()),
			)
		} else {
			workflowAPIResponse = reapplied
		}
	}

	// The API always creates workflows disabled. When the configuration asks for
	// enabled = true, enable it with a follow-up update so state matches the plan. (#175)
	if plan.Enabled.ValueBool() {
		tflog.Debug(ctx, "Enabling newly created workflow", map[string]any{
			"id": workflowAPIResponse.ID,
		})
		enabledWorkflow, enableErr := enableCreatedWorkflow(ctx, r.client, workflowAPIResponse)
		if enableErr != nil {
			// Save the created (disabled) workflow so it is tracked; the error marks it
			// tainted and Terraform recreates it on the next apply.
			var createdState workflowModel
			resp.Diagnostics.Append(createdState.FromAPI(ctx, *workflowAPIResponse)...)
			createdState.IgnoreJSONChanges = plan.IgnoreJSONChanges
			createdState.Description = plan.Description
			resp.Diagnostics.Append(resp.State.Set(ctx, &createdState)...)
			resp.Diagnostics.AddError(
				"Error Enabling SailPoint Workflow",
				fmt.Sprintf("Workflow %q was created but could not be enabled: %s", workflowAPIResponse.ID, enableErr.Error()),
			)
			tflog.Error(ctx, "Failed to enable SailPoint Workflow after create", map[string]any{
				"id":    workflowAPIResponse.ID,
				"error": enableErr.Error(),
			})
			return
		}
		workflowAPIResponse = enabledWorkflow
	}

	// Keep the sent auth references the API left out of its response, so an
	// empty paramID (always dropped) or a reference the API refused to store
	// does not cause "inconsistent result after apply". (#221)
	if steps := nonEmptyStrippedSteps(restoreStrippedAuthRefs(workflowAPIResponse.Definition, apiCreateRequest.Definition)); len(steps) > 0 {
		resp.Diagnostics.AddWarning(
			"SailPoint Did Not Store sp:http Auth References",
			fmt.Sprintf("Workflow %q was created, but SailPoint did not keep the paramID/refID of these steps: %s. "+
				"The configured values are kept in state; the steps may fail at run time until the authentication is set in ISC.",
				workflowAPIResponse.ID, strings.Join(steps, ", ")),
		)
	}

	// Map the API response back to the resource model
	var state workflowModel
	tflog.Debug(ctx, "Mapping SailPoint Workflow API response to resource model", map[string]any{
		"id":   workflowAPIResponse.ID,
		"name": plan.Name.ValueString(),
	})
	resp.Diagnostics.Append(state.FromAPI(ctx, *workflowAPIResponse)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Copy ignore_json_changes from plan (not an API field) and re-inject plan
	// values at each ignored path so server-minted values never enter state.
	state.IgnoreJSONChanges = plan.IgnoreJSONChanges
	resp.Diagnostics.Append(applyIgnoreJSONChanges(&state, &plan, plan.IgnoreJSONChanges)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// description is user-owned (Optional) and the API normalizes "" → null, so
	// preserve the configured value to avoid "inconsistent result after apply". (#136)
	state.Description = plan.Description

	// Set the state
	tflog.Debug(ctx, "Setting state for workflow resource", map[string]any{
		"id":   state.ID.ValueString(),
		"name": plan.Name.ValueString(),
	})
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Info(ctx, "Successfully created SailPoint Workflow resource", map[string]any{
		"id":   state.ID.ValueString(),
		"name": plan.Name.ValueString(),
	})
}

// Read implements resource.Resource.
func (r *workflowResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var priorState workflowModel
	tflog.Debug(ctx, "Getting state for workflow resource read")
	resp.Diagnostics.Append(req.State.Get(ctx, &priorState)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Read the workflow from SailPoint
	tflog.Debug(ctx, "Fetching workflow from SailPoint", map[string]any{
		"id": priorState.ID.ValueString(),
	})
	workflowResponse, err := r.client.GetWorkflow(ctx, priorState.ID.ValueString())
	if err != nil {
		// If resource was deleted outside of Terraform, remove it from state
		if errors.Is(err, client.ErrNotFound) {
			tflog.Info(ctx, "SailPoint Workflow not found, removing from state", map[string]any{
				"id": priorState.ID.ValueString(),
			})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading SailPoint Workflow",
			fmt.Sprintf("Could not read SailPoint Workflow %q: %s", priorState.ID.ValueString(), err.Error()),
		)
		tflog.Error(ctx, "Failed to read SailPoint Workflow", map[string]any{
			"id":    priorState.ID.ValueString(),
			"error": err.Error(),
		})
		return
	}

	if workflowResponse == nil {
		resp.Diagnostics.AddError(
			"Error Reading SailPoint Workflow",
			"Received nil response from SailPoint API",
		)
		return
	}

	// Keep the auth references from prior state that the API leaves out (an
	// empty paramID is never returned), so they do not show as drift. (#221)
	if prior, priorDiags := priorState.ToAPI(ctx); !priorDiags.HasError() {
		restoreStrippedAuthRefs(workflowResponse.Definition, prior.Definition)
	}

	// Map the response to the resource model
	tflog.Debug(ctx, "Mapping SailPoint Workflow API response to resource model", map[string]any{
		"id": priorState.ID.ValueString(),
	})
	var state workflowModel
	resp.Diagnostics.Append(state.FromAPI(ctx, *workflowResponse)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Restore ignore_json_changes from prior state (not an API field) and
	// re-inject prior values at each ignored path to suppress server drift.
	state.IgnoreJSONChanges = priorState.IgnoreJSONChanges
	resp.Diagnostics.Append(applyIgnoreJSONChanges(&state, &priorState, priorState.IgnoreJSONChanges)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// description: the API normalizes "" → null; if the API value and the prior
	// value are both empty (null or ""), keep prior to avoid spurious drift. (#136)
	if stringsEmptyEquivalent(state.Description, priorState.Description) {
		state.Description = priorState.Description
	}

	// Set the state
	tflog.Debug(ctx, "Setting state for workflow resource", map[string]any{
		"id": state.ID.ValueString(),
	})
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Info(ctx, "Successfully read SailPoint Workflow resource", map[string]any{
		"id":   state.ID.ValueString(),
		"name": state.Name.ValueString(),
	})
}

// Update implements resource.Resource.
func (r *workflowResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan workflowModel
	tflog.Debug(ctx, "Getting plan for workflow resource update")
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get the current state to retrieve the ID
	var state workflowModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Map resource model to API model
	tflog.Debug(ctx, "Mapping workflow resource model to API update request", map[string]any{
		"id":   state.ID.ValueString(),
		"name": plan.Name.ValueString(),
	})
	apiUpdateRequest, diags := plan.ToAPIUpdate(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Preserve the trigger from current state (managed by workflow_trigger resource)
	if !state.Trigger.IsNull() && !state.Trigger.IsUnknown() {
		var trigger client.WorkflowTriggerAPI
		if err := json.Unmarshal([]byte(state.Trigger.ValueString()), &trigger); err == nil {
			apiUpdateRequest.Trigger = &trigger
		}
	}

	// Update the workflow via the API client using PUT (full update)
	tflog.Debug(ctx, "Updating workflow via SailPoint API", map[string]any{
		"id": state.ID.ValueString(),
	})
	workflowAPIResponse, err := r.client.UpdateWorkflow(ctx, state.ID.ValueString(), &apiUpdateRequest)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating SailPoint Workflow",
			fmt.Sprintf("Could not update SailPoint Workflow %q: %s", state.ID.ValueString(), err.Error()),
		)
		tflog.Error(ctx, "Failed to update SailPoint Workflow", map[string]any{
			"id":    state.ID.ValueString(),
			"error": err.Error(),
		})
		return
	}

	if workflowAPIResponse == nil {
		resp.Diagnostics.AddError(
			"Error Updating SailPoint Workflow",
			"Received nil response from SailPoint API",
		)
		return
	}

	// Keep the sent auth references the API leaves out of its response. (#221)
	restoreStrippedAuthRefs(workflowAPIResponse.Definition, apiUpdateRequest.Definition)

	// Map the API response back to the resource model
	var newState workflowModel
	tflog.Debug(ctx, "Mapping SailPoint Workflow API response to resource model", map[string]any{
		"id": state.ID.ValueString(),
	})
	resp.Diagnostics.Append(newState.FromAPI(ctx, *workflowAPIResponse)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Copy ignore_json_changes from plan (not an API field) and re-inject
	// prior-state values at each ignored path to suppress server drift.
	newState.IgnoreJSONChanges = plan.IgnoreJSONChanges
	resp.Diagnostics.Append(applyIgnoreJSONChanges(&newState, &state, plan.IgnoreJSONChanges)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Preserve the configured description (see #136 note in Create).
	newState.Description = plan.Description

	// Set the state
	tflog.Debug(ctx, "Setting state for workflow resource", map[string]any{
		"id": newState.ID.ValueString(),
	})
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Info(ctx, "Successfully updated SailPoint Workflow resource", map[string]any{
		"id":   newState.ID.ValueString(),
		"name": newState.Name.ValueString(),
	})
}

// Delete implements resource.Resource.
func (r *workflowResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state workflowModel
	tflog.Debug(ctx, "Getting state for workflow resource deletion")
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Workflows must be disabled before deletion
	// Check if workflow is enabled and disable it first if needed
	if !state.Enabled.IsNull() && state.Enabled.ValueBool() {
		tflog.Info(ctx, "Workflow is enabled, disabling before deletion", map[string]any{
			"id": state.ID.ValueString(),
		})

		// Convert to API model and disable
		apiWorkflow, diags := state.ToAPIUpdate(ctx)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		falseVal := false
		apiWorkflow.Enabled = &falseVal

		// Update to disable the workflow
		_, err := r.client.UpdateWorkflow(ctx, state.ID.ValueString(), &apiWorkflow)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Disabling Workflow",
				fmt.Sprintf("Could not disable workflow %q before deletion: %s", state.ID.ValueString(), err.Error()),
			)
			return
		}

		tflog.Info(ctx, "Workflow disabled successfully before deletion", map[string]any{
			"id": state.ID.ValueString(),
		})
	}

	tflog.Debug(ctx, "Deleting workflow via SailPoint API", map[string]any{
		"id": state.ID.ValueString(),
	})
	err := r.client.DeleteWorkflow(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting SailPoint Workflow",
			fmt.Sprintf("Could not delete SailPoint Workflow %q: %s", state.ID.ValueString(), err.Error()),
		)
		tflog.Error(ctx, "Failed to delete SailPoint Workflow", map[string]any{
			"id":    state.ID.ValueString(),
			"error": err.Error(),
		})
		return
	}
	tflog.Info(ctx, "Successfully deleted SailPoint Workflow resource", map[string]any{
		"id": state.ID.ValueString(),
	})
}

// ImportState implements resource.ResourceWithImportState.
func (r *workflowResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "Importing workflow resource", map[string]any{
		"id": req.ID,
	})

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)

	tflog.Info(ctx, "Successfully imported SailPoint Workflow resource", map[string]any{
		"id": req.ID,
	})
}

// UpgradeState implements resource.ResourceWithUpgradeState.
func (r *workflowResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema:   priorWorkflowSchemaV0(),
			StateUpgrader: upgradeWorkflowStateV0ToV2,
		},
		1: {
			PriorSchema:   priorWorkflowSchemaV1(),
			StateUpgrader: upgradeWorkflowStateV1ToV2,
		},
	}
}

// stringsEmptyEquivalent reports whether both values are "empty" — i.e. each is
// either null or the empty string. Used to treat the SailPoint API's "" → null
// normalization of optional string fields as a non-change (#136).
func stringsEmptyEquivalent(a, b types.String) bool {
	emptyA := a.IsNull() || a.ValueString() == ""
	emptyB := b.IsNull() || b.ValueString() == ""
	return emptyA && emptyB
}
