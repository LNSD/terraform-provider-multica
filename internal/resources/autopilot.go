package resources

import (
	"context"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// The values the server accepts for an autopilot's assignee type, status
// and execution mode. Upstream: isValidAutopilotAssigneeType, CreateAutopilot
// and UpdateAutopilot in server/internal/handler/autopilot.go. The status
// "archived" is left out: destroying the resource archives the autopilot.
var (
	autopilotAssigneeTypes  = []string{string(client.AutopilotAssigneeAgent), string(client.AutopilotAssigneeSquad)}
	autopilotStatuses       = []string{string(client.AutopilotActive), string(client.AutopilotPaused)}
	autopilotExecutionModes = []string{string(client.AutopilotCreateIssue), string(client.AutopilotRunOnly)}
)

var (
	_ resource.ResourceWithConfigure      = &autopilotResource{}
	_ resource.ResourceWithImportState    = &autopilotResource{}
	_ resource.ResourceWithIdentity       = &autopilotResource{}
	_ resource.ResourceWithValidateConfig = &autopilotResource{}
)

// NewAutopilotResource returns the multica_autopilot resource.
func NewAutopilotResource() resource.Resource {
	return &autopilotResource{}
}

// NewAutopilotListResource returns the multica_autopilot list resource, which finds the
// workspace's objects for `terraform query`.
func NewAutopilotListResource() list.ListResource {
	return newListResource(&autopilotResource{}, listAutopilots)
}

// autopilotResource manages one Multica autopilot.
type autopilotResource struct {
	client *client.Client
}

// autopilotModel maps the multica_autopilot schema.
type autopilotModel struct {
	ID                 types.String `tfsdk:"id"`
	Title              types.String `tfsdk:"title"`
	Description        types.String `tfsdk:"description"`
	ProjectID          types.String `tfsdk:"project_id"`
	AssigneeType       types.String `tfsdk:"assignee_type"`
	AssigneeID         types.String `tfsdk:"assignee_id"`
	Status             types.String `tfsdk:"status"`
	ExecutionMode      types.String `tfsdk:"execution_mode"`
	IssueTitleTemplate types.String `tfsdk:"issue_title_template"`
	DeletionProtection types.Bool   `tfsdk:"deletion_protection"`
}

func (r *autopilotResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_autopilot"
}

func (r *autopilotResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An autopilot in the Multica workspace: work an agent or squad does on its triggers. " +
			"Its triggers are managed by `multica_autopilot_trigger`. Destroying the resource archives the autopilot, which keeps its run history.",
		Attributes: map[string]schema.Attribute{
			"deletion_protection": deletionProtectionAttribute("autopilot"),
			"id": schema.StringAttribute{
				Description: "UUID of the autopilot. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"title": schema.StringAttribute{
				Description: "Name of the autopilot.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Prompt given to the assignee on each run." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": schema.StringAttribute{
				Description: "UUID of the project the autopilot's issues are filed in." +
					" Left unset, Terraform does not manage it, so a project set in Multica is kept; `\"\"` removes it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"assignee_type": schema.StringAttribute{
				Description: "What `assignee_id` names: `agent` or `squad`. A squad runs on its leader. Defaults to `agent`." +
					" It keeps a default because it is sent with `assignee_id`, which Terraform always manages: the two must name the same assignee.",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(string(client.AutopilotAssigneeAgent)),
			},
			"assignee_id": schema.StringAttribute{
				Description: "UUID of the agent or squad that does the work. An active autopilot needs an assignee with a runtime.",
				Required:    true,
			},
			"status": schema.StringAttribute{
				Description: "`active` (fires on its triggers) or `paused`." +
					" Left unset, Terraform does not manage it, so the autopilot can be paused and resumed in Multica and an apply keeps that; a new autopilot is `active`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"execution_mode": schema.StringAttribute{
				Description: "`create_issue` (each run files an issue) or `run_only`." +
					" Left unset, Terraform does not manage it, so a mode set in Multica is kept; a new autopilot is `create_issue`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"issue_title_template": schema.StringAttribute{
				Description: "Title of the issues the autopilot files." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *autopilotResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *autopilotResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *autopilotResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config autopilotModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.AssigneeType) && !slices.Contains(autopilotAssigneeTypes, config.AssigneeType.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("assignee_type"),
			"Invalid autopilot assignee type",
			fmt.Sprintf("The assignee type %q is not supported. Use one of %q.", config.AssigneeType.ValueString(), autopilotAssigneeTypes),
		)
	}
	if isKnown(config.Status) && !slices.Contains(autopilotStatuses, config.Status.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("status"),
			"Invalid autopilot status",
			fmt.Sprintf("The status %q is not supported. Use one of %q; destroy the resource to archive the autopilot.", config.Status.ValueString(), autopilotStatuses),
		)
	}
	if isKnown(config.ExecutionMode) && !slices.Contains(autopilotExecutionModes, config.ExecutionMode.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("execution_mode"),
			"Invalid autopilot execution mode",
			fmt.Sprintf("The execution mode %q is not supported. Use one of %q.", config.ExecutionMode.ValueString(), autopilotExecutionModes),
		)
	}
}

func (r *autopilotResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config autopilotModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The server requires an execution mode; create_issue is what a new
	// autopilot gets when the configuration leaves it unset.
	executionMode := client.AutopilotCreateIssue
	if isKnown(config.ExecutionMode) {
		executionMode = client.AutopilotExecutionMode(config.ExecutionMode.ValueString())
	}
	// Only what the configuration sets is sent. An empty text or project
	// means none, so it is not sent either.
	request := client.CreateAutopilotRequest{
		Title:              plan.Title.ValueString(),
		Description:        nonEmptyPointer(config.Description),
		ProjectID:          (*client.ProjectID)(nonEmptyPointer(config.ProjectID)),
		AssigneeType:       client.AutopilotAssigneeType(plan.AssigneeType.ValueString()),
		AssigneeID:         plan.AssigneeID.ValueString(),
		ExecutionMode:      executionMode,
		IssueTitleTemplate: nonEmptyPointer(config.IssueTitleTemplate),
	}
	autopilot, err := r.client.Autopilots.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create autopilot",
			fmt.Sprintf("Creating autopilot %q in Multica failed: %s.", plan.Title.ValueString(), err),
		)
		return
	}

	// The server creates every autopilot active; a paused one is paused
	// right after. If that fails the autopilot exists, so its ID goes into
	// the state and Terraform marks the resource tainted.
	if isKnown(config.Status) && config.Status.ValueString() != string(autopilot.Status) {
		id := autopilot.ID
		status := client.AutopilotStatus(config.Status.ValueString())
		autopilot, err = r.client.Autopilots.Update(ctx, id, client.UpdateAutopilotRequest{Status: &status})
		if err != nil {
			resp.Diagnostics.AddError(
				"Unable to set autopilot status",
				fmt.Sprintf("Setting the status of the new autopilot %q in Multica failed: %s.", id, err),
			)
			plan.ID = types.StringValue(string(id))
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
			return
		}
	}

	applyAutopilot(&plan, autopilot)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *autopilotResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state autopilotModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	defaultDeletionProtectionIfNull(&state.DeletionProtection)

	id := client.AutopilotID(state.ID.ValueString())
	autopilot, err := r.client.Autopilots.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read autopilot",
			fmt.Sprintf("Reading autopilot %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}
	// Deleting an autopilot archives it. An archived autopilot is gone as
	// far as Terraform is concerned.
	if autopilot.Status == client.AutopilotArchived {
		resp.State.RemoveResource(ctx)
		return
	}

	applyAutopilot(&state, autopilot)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *autopilotResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config autopilotModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The title and the assignee are always sent; an optional attribute only
	// when the configuration sets it, so the server keeps a value set in
	// Multica. An empty project removes it.
	title := plan.Title.ValueString()
	assigneeType := client.AutopilotAssigneeType(plan.AssigneeType.ValueString())
	assigneeID := plan.AssigneeID.ValueString()
	request := client.UpdateAutopilotRequest{
		Title:              &title,
		Description:        config.Description.ValueStringPointer(),
		ProjectID:          (*client.ProjectID)(config.ProjectID.ValueStringPointer()),
		AssigneeType:       &assigneeType,
		AssigneeID:         &assigneeID,
		Status:             (*client.AutopilotStatus)(config.Status.ValueStringPointer()),
		ExecutionMode:      (*client.AutopilotExecutionMode)(config.ExecutionMode.ValueStringPointer()),
		IssueTitleTemplate: config.IssueTitleTemplate.ValueStringPointer(),
	}
	id := client.AutopilotID(state.ID.ValueString())
	autopilot, err := r.client.Autopilots.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update autopilot",
			fmt.Sprintf("Updating autopilot %q in Multica failed: %s.", id, err),
		)
		return
	}

	applyAutopilot(&plan, autopilot)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *autopilotResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state autopilotModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	checkDeletionProtection(state.DeletionProtection, "autopilot", state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.AutopilotID(state.ID.ValueString())
	err := r.client.Autopilots.Delete(ctx, id)
	// An autopilot already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete autopilot",
			fmt.Sprintf("Archiving autopilot %q in Multica failed: %s. Check that the token may manage the autopilot.", id, err),
		)
	}
}

func (r *autopilotResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// applyAutopilot copies what the server returned into model.
func applyAutopilot(model *autopilotModel, autopilot *client.Autopilot) {
	model.ID = types.StringValue(string(autopilot.ID))
	model.Title = types.StringValue(autopilot.Title)
	// A text or project the autopilot does not have is stored as "", the
	// value that clears it, so a configuration holding "" plans no change.
	model.Description = types.StringValue(stringOrEmpty(autopilot.Description))
	model.ProjectID = types.StringValue(stringOrEmpty((*string)(autopilot.ProjectID)))
	model.AssigneeType = types.StringValue(string(autopilot.AssigneeType))
	model.AssigneeID = types.StringValue(autopilot.AssigneeID)
	model.Status = types.StringValue(string(autopilot.Status))
	model.ExecutionMode = types.StringValue(string(autopilot.ExecutionMode))
	model.IssueTitleTemplate = types.StringValue(stringOrEmpty(autopilot.IssueTitleTemplate))
}

// listAutopilots is the lister of multica_autopilot.
func listAutopilots(ctx context.Context, c *client.Client) ([]listedObject, error) {
	autopilots, err := c.Autopilots.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, 0, len(autopilots))
	for _, autopilot := range autopilots {
		if autopilot.Status != client.AutopilotArchived {
			objects = append(objects, idObject(string(autopilot.ID), autopilot.Title))
		}
	}
	return objects, nil
}
