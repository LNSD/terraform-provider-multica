package resources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = &runtimeProfileResource{}
	_ resource.ResourceWithImportState    = &runtimeProfileResource{}
	_ resource.ResourceWithIdentity       = &runtimeProfileResource{}
	_ resource.ResourceWithValidateConfig = &runtimeProfileResource{}
)

// NewRuntimeProfileResource returns the multica_runtime_profile resource.
func NewRuntimeProfileResource() resource.Resource {
	return &runtimeProfileResource{}
}

// NewRuntimeProfileListResource returns the multica_runtime_profile list resource, which finds the
// workspace's objects for `terraform query`.
func NewRuntimeProfileListResource() list.ListResource {
	return newListResource(&runtimeProfileResource{}, listRuntimeProfiles)
}

// runtimeProfileResource manages one custom runtime profile of the workspace.
type runtimeProfileResource struct {
	client *client.Client
}

// runtimeProfileModel maps the multica_runtime_profile schema.
type runtimeProfileModel struct {
	ID             types.String `tfsdk:"id"`
	DisplayName    types.String `tfsdk:"display_name"`
	RuntimeType    types.String `tfsdk:"runtime_type"`
	CommandName    types.String `tfsdk:"command_name"`
	DaemonID       types.String `tfsdk:"daemon_id"`
	Description    types.String `tfsdk:"description"`
	FixedArgs      types.List   `tfsdk:"fixed_args"`
	Enabled        types.Bool   `tfsdk:"enabled"`
	ProtocolFamily types.String `tfsdk:"protocol_family"`
}

func (r *runtimeProfileResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_runtime_profile"
}

func (r *runtimeProfileResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A custom runtime profile: the command a machine's daemon launches for a custom runtime, and the arguments every agent on it inherits. The daemon registers the runtime once it picks the profile up; the provider does not wait for it. Destroying the profile also removes the runtimes registered from it, and Multica refuses while active agents are bound to them; the provider never unbinds or archives agents. Otherwise Multica unbinds archived agents from those runtimes, cancels their running tasks and deletes their system agents. Only workspace owners and admins can manage profiles.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the profile. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				Description: "Name, unique in the workspace.",
				Required:    true,
			},
			"runtime_type": schema.StringAttribute{
				Description: "Compatibility target the runtime speaks, one of the agent backends the server supports, for example `claude` or `codex`. Changing it replaces the profile, with the effects of destroying it.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"command_name": schema.StringAttribute{
				Description: "Executable the daemon resolves on the machine's PATH, a single token. Put arguments in `fixed_args`.",
				Required:    true,
			},
			"daemon_id": schema.StringAttribute{
				Description: "ID of the machine the profile is bound to, for example `data.multica_runtime.example.daemon_id`. The machine must have registered a local runtime. Multica cannot move a profile to another machine, so changing it replaces the profile, with the effects of destroying it.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Description:   "Free-text summary. Left unset, Terraform does not manage it and a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"fixed_args": schema.ListAttribute{
				Description: "Arguments every agent on the runtime inherits. Each must be non-empty, and Multica refuses ones that look like credentials. " +
					"Left unset, the arguments on the server are not managed; `[]` removes every argument.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the daemon registers the runtime. " +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept; `true` or `false` sets it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"protocol_family": schema.StringAttribute{
				Description: "Protocol the runtime speaks, which follows from `runtime_type`.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *runtimeProfileResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *runtimeProfileResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *runtimeProfileResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config runtimeProfileModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	validateRuntimeProfileStrings(config, &resp.Diagnostics)
}

func (r *runtimeProfileResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config runtimeProfileModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateRuntimeProfileStrings(plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	// Left unset, no arguments are sent: the arguments are not managed.
	fixedArgs := []string{}
	resp.Diagnostics.Append(config.FixedArgs.ElementsAs(ctx, &fixedArgs, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Left unset, enabled is not sent and the server sets it.
	request := client.CreateRuntimeProfileRequest{
		DaemonID:    client.DaemonID(plan.DaemonID.ValueString()),
		DisplayName: plan.DisplayName.ValueString(),
		RuntimeType: plan.RuntimeType.ValueString(),
		CommandName: plan.CommandName.ValueString(),
		Description: config.Description.ValueStringPointer(),
		FixedArgs:   fixedArgs,
		Enabled:     config.Enabled.ValueBoolPointer(),
	}
	profile, err := r.client.RuntimeProfiles.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create runtime profile",
			fmt.Sprintf("Creating runtime profile %q in Multica failed: %s. Display names must be unique in the workspace, the machine must have registered a local runtime, and only workspace owners and admins can create profiles.", request.DisplayName, err),
		)
		return
	}

	resp.Diagnostics.Append(applyRuntimeProfile(ctx, &plan, profile)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *runtimeProfileResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state runtimeProfileModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.RuntimeProfileID(state.ID.ValueString())
	profile, err := r.client.RuntimeProfiles.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read runtime profile",
			fmt.Sprintf("Reading runtime profile %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}

	resp.Diagnostics.Append(applyRuntimeProfile(ctx, &state, profile)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *runtimeProfileResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config runtimeProfileModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	displayName := plan.DisplayName.ValueString()
	commandName := plan.CommandName.ValueString()
	// Left unset, the description and enabled are not sent and the server keeps them.
	request := client.UpdateRuntimeProfileRequest{
		DisplayName: &displayName,
		CommandName: &commandName,
		Description: config.Description.ValueStringPointer(),
		Enabled:     config.Enabled.ValueBoolPointer(),
	}
	// Left unset, the field is not sent and the server keeps its arguments.
	if !config.FixedArgs.IsNull() {
		fixedArgs := []string{}
		resp.Diagnostics.Append(config.FixedArgs.ElementsAs(ctx, &fixedArgs, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		request.FixedArgs = &fixedArgs
	}

	id := client.RuntimeProfileID(state.ID.ValueString())
	profile, err := r.client.RuntimeProfiles.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update runtime profile",
			fmt.Sprintf("Updating runtime profile %q in Multica failed: %s.", id, err),
		)
		return
	}

	resp.Diagnostics.Append(applyRuntimeProfile(ctx, &plan, profile)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *runtimeProfileResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state runtimeProfileModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.RuntimeProfileID(state.ID.ValueString())
	err := r.client.RuntimeProfiles.Delete(ctx, id)
	// A profile already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete runtime profile",
			fmt.Sprintf("Deleting runtime profile %q (%s) in Multica failed: %s.", state.DisplayName.ValueString(), id, err),
		)
	}
}

func (r *runtimeProfileResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// validateRuntimeProfileStrings rejects the required strings Multica would
// trim or refuse empty. An empty daemon_id is worse: Multica then picks a
// machine from the token's owner. Create checks again, so a value unknown at
// plan time cannot reach the server empty.
func validateRuntimeProfileStrings(model runtimeProfileModel, diags *diag.Diagnostics) {
	for _, field := range []struct {
		attribute string
		value     types.String
	}{
		{"display_name", model.DisplayName},
		{"runtime_type", model.RuntimeType},
		{"command_name", model.CommandName},
		{"daemon_id", model.DaemonID},
	} {
		if !isKnown(field.value) {
			continue
		}
		value := field.value.ValueString()
		if value == "" {
			diags.AddAttributeError(
				path.Root(field.attribute),
				"Invalid runtime profile "+field.attribute,
				fmt.Sprintf("The %s is empty. Set a value.", field.attribute),
			)
		} else if hasSurroundingSpace(value) {
			diags.AddAttributeError(
				path.Root(field.attribute),
				"Invalid runtime profile "+field.attribute,
				fmt.Sprintf("The %s %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", field.attribute, value),
			)
		}
	}
}

// applyRuntimeProfile copies what the server returned into model.
func applyRuntimeProfile(ctx context.Context, model *runtimeProfileModel, profile *client.RuntimeProfile) diag.Diagnostics {
	fixedArgs, diags := types.ListValueFrom(ctx, types.StringType, profile.FixedArgs)
	model.ID = types.StringValue(string(profile.ID))
	model.DisplayName = types.StringValue(profile.DisplayName)
	model.RuntimeType = types.StringValue(profile.RuntimeType)
	model.CommandName = types.StringValue(profile.CommandName)
	model.DaemonID = daemonIDValue(profile.DaemonID)
	// Multica sends null for a description never set, and "" once cleared.
	model.Description = types.StringValue("")
	if profile.Description != nil {
		model.Description = types.StringValue(*profile.Description)
	}
	model.FixedArgs = fixedArgs
	model.Enabled = types.BoolValue(profile.Enabled)
	model.ProtocolFamily = types.StringValue(profile.ProtocolFamily)
	return diags
}

// daemonIDValue converts a nullable daemon ID to a Terraform string.
func daemonIDValue(id *client.DaemonID) types.String {
	if id == nil {
		return types.StringNull()
	}
	return types.StringValue(string(*id))
}

// listRuntimeProfiles is the lister of multica_runtime_profile.
func listRuntimeProfiles(ctx context.Context, c *client.Client) ([]listedObject, error) {
	profiles, err := c.RuntimeProfiles.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, len(profiles))
	for i, profile := range profiles {
		objects[i] = idObject(string(profile.ID), profile.DisplayName)
	}
	return objects, nil
}
