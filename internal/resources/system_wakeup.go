package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = &systemWakeupResource{}
	_ resource.ResourceWithImportState    = &systemWakeupResource{}
	_ resource.ResourceWithIdentity       = &systemWakeupResource{}
	_ resource.ResourceWithValidateConfig = &systemWakeupResource{}
)

// NewSystemWakeupResource returns the multica_system_wakeup resource.
func NewSystemWakeupResource() resource.Resource {
	return &systemWakeupResource{}
}

// systemWakeupResource manages the workspace default of a platform wakeup
// rule. Every rule always exists, so the resource adopts it and, like
// multica_workspace_settings, refuses to when a configured value differs.
type systemWakeupResource struct {
	client *client.Client
}

// systemWakeupModel maps the multica_system_wakeup schema.
type systemWakeupModel struct {
	WorkspaceID        types.String `tfsdk:"workspace_id"`
	Rule               types.String `tfsdk:"rule"`
	Enabled            types.Bool   `tfsdk:"enabled"`
	Instruction        types.String `tfsdk:"instruction"`
	BuiltinInstruction types.String `tfsdk:"builtin_instruction"`
	Customized         types.Int64  `tfsdk:"customized"`
}

// systemWakeupIdentity is the identity of multica_system_wakeup.
type systemWakeupIdentity struct {
	WorkspaceID types.String `tfsdk:"workspace_id"`
	Rule        types.String `tfsdk:"rule"`
}

func (r *systemWakeupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_wakeup"
}

func (r *systemWakeupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The workspace default of a platform wakeup rule: whether it is on, and the instruction it gives the agent it wakes. " +
			"The `child_done` rule wakes a parent issue's assignee when a stage of its sub-issues closes. " +
			"Every issue whose rule nobody changed by hand follows this default, so turning it on or off applies to those issues at once. " +
			"Declare it once per rule. Creating the resource adopts the rule, and fails when an attribute the configuration sets differs from what Multica holds: import the resource first, then apply to change it. " +
			"Destroying the resource changes nothing in Multica. " +
			"Only workspace owners and admins may change it, with a personal access token: Multica refuses the task token of an agent run.",
		Attributes: map[string]schema.Attribute{
			"workspace_id": schema.StringAttribute{
				Description:   "UUID of the workspace.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"rule": schema.StringAttribute{
				Description:   "Key of the rule. `child_done` is the only rule. Changing it replaces the resource.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.OneOf(client.SystemWakeupRuleChildDone)},
			},
			"enabled": schema.BoolAttribute{
				Description:   "Whether the rule wakes anyone. Left unset, Terraform does not manage it, so a change made in Multica is kept. Defaults to `true` in Multica.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"instruction": schema.StringAttribute{
				Description: fmt.Sprintf("Instruction the woken agent receives, at most %d bytes, without surrounding whitespace (`chomp()` a heredoc). ", client.MaxSystemWakeupInstruction) +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` gives runs `builtin_instruction`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"builtin_instruction": schema.StringAttribute{
				Description:   "The platform's instruction, which runs receive while `instruction` is empty.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"customized": schema.Int64Attribute{
				Description: "Number of open issues whose rule a person changed by hand; they do not follow this default.",
				Computed:    true,
			},
		},
	}
}

func (r *systemWakeupResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"workspace_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the workspace.",
			},
			"rule": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The key of the rule.",
			},
		},
	}
}

func (r *systemWakeupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *systemWakeupResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config systemWakeupModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !isKnown(config.Instruction) {
		return
	}
	// Multica trims the instruction, which would never match the state, and
	// refuses one longer than the limit.
	instruction := config.Instruction.ValueString()
	if hasSurroundingSpace(instruction) {
		resp.Diagnostics.AddAttributeError(
			path.Root("instruction"),
			"Invalid system wakeup instruction",
			surroundingSpaceDetail("instruction")+heredocHint,
		)
	}
	if len(instruction) > client.MaxSystemWakeupInstruction {
		resp.Diagnostics.AddAttributeError(
			path.Root("instruction"),
			"Invalid system wakeup instruction",
			fmt.Sprintf("The instruction is %d bytes long. Multica accepts at most %d.", len(instruction), client.MaxSystemWakeupInstruction),
		)
	}
}

func (r *systemWakeupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var config systemWakeupModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Writing here would replace a default set outside Terraform without
	// showing it in the plan, and destroy cannot restore it. Adopt the rule
	// only when it already matches; importing brings a different value into
	// the plan instead.
	name := config.Rule.ValueString()
	rule, err := r.client.SystemWakeups.Get(ctx, name)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read system wakeup",
			fmt.Sprintf("Reading system wakeup %q failed: %s. Check the provider's workspace setting and that the token can access it.", name, err),
		)
		return
	}
	if systemWakeupUpdateFor(config, rule) != nil {
		workspaceID := r.client.WorkspaceID()
		resp.Diagnostics.AddError(
			"System wakeup differs from the configuration",
			fmt.Sprintf("System wakeup %q holds a default that differs from the configuration, and creating the resource would replace it. "+
				"Import the existing default first, then apply to change it:\n\n  terraform import multica_system_wakeup.<name> %s/%s", name, workspaceID, name),
		)
		return
	}

	state := systemWakeupToModel(r.client.WorkspaceID(), rule)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, systemWakeupIdentityOf(state))...)
}

func (r *systemWakeupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state systemWakeupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(checkStateWorkspace(r.client, state.WorkspaceID, "a rule")...)
	if resp.Diagnostics.HasError() {
		return
	}
	rule := state.Rule.ValueString()
	current, err := r.client.SystemWakeups.Get(ctx, rule)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read system wakeup",
			fmt.Sprintf("Reading system wakeup %q failed: %s. Check that the token can access the workspace.", rule, err),
		)
		return
	}

	state = systemWakeupToModel(r.client.WorkspaceID(), current)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, systemWakeupIdentityOf(state))...)
}

func (r *systemWakeupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var config, state systemWakeupModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(checkStateWorkspace(r.client, state.WorkspaceID, "a rule")...)
	if resp.Diagnostics.HasError() {
		return
	}
	rule, diags := r.apply(ctx, config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	state = systemWakeupToModel(r.client.WorkspaceID(), rule)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, systemWakeupIdentityOf(state))...)
}

// Delete only forgets the resource: the rule always exists, and its previous
// default is not known to restore.
func (r *systemWakeupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state systemWakeupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.AddWarning(
		"Wakeup rule left unchanged in Multica",
		fmt.Sprintf("The wakeup rule %q of workspace %q is no longer managed by Terraform but keeps its current default in Multica, because the rule always exists and its previous default is not known. Change it in Multica if that default is no longer wanted.",
			state.Rule.ValueString(), state.WorkspaceID.ValueString()),
	)
}

func (r *systemWakeupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var identity systemWakeupIdentity
	if req.ID != "" {
		workspaceID, rule, ok := strings.Cut(req.ID, "/")
		if !ok || workspaceID == "" || rule == "" {
			resp.Diagnostics.AddError(
				"Invalid import ID",
				fmt.Sprintf("The import ID %q is not <workspace_id>/<rule>.", req.ID),
			)
			return
		}
		identity = systemWakeupIdentity{WorkspaceID: types.StringValue(workspaceID), Rule: types.StringValue(rule)}
	} else {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("workspace_id"), identity.WorkspaceID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("rule"), identity.Rule)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
}

// apply reads the rule, writes the configured attributes that differ from
// it, and returns the rule Multica holds afterwards. When nothing differs it
// sends no write: turning the rule on or off rewrites every issue that
// follows the default.
func (r *systemWakeupResource) apply(ctx context.Context, config systemWakeupModel) (*client.SystemWakeup, diag.Diagnostics) {
	var diags diag.Diagnostics
	rule := config.Rule.ValueString()
	current, err := r.client.SystemWakeups.Get(ctx, rule)
	if err != nil {
		diags.AddError(
			"Unable to read system wakeup",
			fmt.Sprintf("Reading system wakeup %q failed: %s. Check the provider's workspace setting and that the token can access it.", rule, err),
		)
		return nil, diags
	}
	update := systemWakeupUpdateFor(config, current)
	if update == nil {
		return current, diags
	}
	updated, err := r.client.SystemWakeups.Update(ctx, rule, *update)
	if err != nil {
		diags.AddError(
			"Unable to update system wakeup",
			fmt.Sprintf("Updating system wakeup %q failed: %s. Only workspace owners and admins may change it, and only with a personal access token, not an agent's task token.", rule, err),
		)
	}
	return updated, diags
}

// systemWakeupUpdateFor returns the write that makes current match the
// attributes config sets, or nil when it already does.
func systemWakeupUpdateFor(config systemWakeupModel, current *client.SystemWakeup) *client.UpdateSystemWakeupRequest {
	var update client.UpdateSystemWakeupRequest
	if isKnown(config.Enabled) && config.Enabled.ValueBool() != current.Enabled {
		enabled := config.Enabled.ValueBool()
		update.Enabled = &enabled
	}
	if isKnown(config.Instruction) && config.Instruction.ValueString() != current.Instruction {
		instruction := config.Instruction.ValueString()
		update.Instruction = &instruction
	}
	if update.Enabled == nil && update.Instruction == nil {
		return nil
	}
	return &update
}

// systemWakeupToModel builds the state from the rule the server returned.
func systemWakeupToModel(workspaceID client.WorkspaceID, rule *client.SystemWakeup) systemWakeupModel {
	return systemWakeupModel{
		WorkspaceID:        types.StringValue(string(workspaceID)),
		Rule:               types.StringValue(rule.Rule),
		Enabled:            types.BoolValue(rule.Enabled),
		Instruction:        types.StringValue(rule.Instruction),
		BuiltinInstruction: types.StringValue(rule.BuiltinInstruction),
		Customized:         types.Int64Value(rule.Customized),
	}
}

// systemWakeupIdentityOf returns the identity of the rule model names.
func systemWakeupIdentityOf(model systemWakeupModel) systemWakeupIdentity {
	return systemWakeupIdentity{WorkspaceID: model.WorkspaceID, Rule: model.Rule}
}
