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

// The values the server accepts for a project's status, priority and lead
// type. Upstream: validProjectStatuses and validProjectPriorities in
// server/internal/handler/project.go.
var (
	projectStatuses = []string{
		string(client.ProjectPlanned), string(client.ProjectInProgress), string(client.ProjectPaused),
		string(client.ProjectCompleted), string(client.ProjectCancelled),
	}
	projectPriorities = []string{
		string(client.ProjectPriorityUrgent), string(client.ProjectPriorityHigh), string(client.ProjectPriorityMedium),
		string(client.ProjectPriorityLow), string(client.ProjectPriorityNone),
	}
	projectLeadTypes = []string{string(client.ProjectLeadMember), string(client.ProjectLeadAgent)}
)

var (
	_ resource.ResourceWithConfigure      = &projectResource{}
	_ resource.ResourceWithImportState    = &projectResource{}
	_ resource.ResourceWithIdentity       = &projectResource{}
	_ resource.ResourceWithValidateConfig = &projectResource{}
)

// NewProjectResource returns the multica_project resource.
func NewProjectResource() resource.Resource {
	return &projectResource{}
}

// NewProjectListResource returns the multica_project list resource, which finds the
// workspace's objects for `terraform query`.
func NewProjectListResource() list.ListResource {
	return newListResource(&projectResource{}, listProjects)
}

// projectResource manages one Multica project.
type projectResource struct {
	client *client.Client
}

// projectModel maps the multica_project schema.
type projectModel struct {
	ID                 types.String `tfsdk:"id"`
	Title              types.String `tfsdk:"title"`
	Description        types.String `tfsdk:"description"`
	Icon               types.String `tfsdk:"icon"`
	Status             types.String `tfsdk:"status"`
	Priority           types.String `tfsdk:"priority"`
	LeadType           types.String `tfsdk:"lead_type"`
	LeadID             types.String `tfsdk:"lead_id"`
	StartDate          types.String `tfsdk:"start_date"`
	DueDate            types.String `tfsdk:"due_date"`
	DeletionProtection types.Bool   `tfsdk:"deletion_protection"`
}

func (r *projectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (r *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A project in the Multica workspace. Destroying the resource deletes the project.",
		Attributes: map[string]schema.Attribute{
			"deletion_protection": deletionProtectionAttribute("project"),
			"id": schema.StringAttribute{
				Description: "UUID of the project. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"title": schema.StringAttribute{
				Description: "Name of the project.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Free-text description.",
				Optional:    true,
			},
			"icon": schema.StringAttribute{
				Description: "Emoji or short text shown next to the title.",
				Optional:    true,
			},
			"status": schema.StringAttribute{
				Description: "One of `planned`, `in_progress`, `paused`, `completed`, `cancelled`. Defaults to `planned`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(string(client.ProjectPlanned)),
			},
			"priority": schema.StringAttribute{
				Description: "One of `urgent`, `high`, `medium`, `low`, `none`. Defaults to `none`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(string(client.ProjectPriorityNone)),
			},
			"lead_type": schema.StringAttribute{
				Description: "What `lead_id` names: `member` or `agent`. Set together with `lead_id`.",
				Optional:    true,
			},
			"lead_id": schema.StringAttribute{
				Description: "UUID of the member or agent leading the project. Set together with `lead_type`. For a member, use `multica_member.user_id`.",
				Optional:    true,
			},
			"start_date": schema.StringAttribute{
				Description: "Start day, as `YYYY-MM-DD`.",
				Optional:    true,
			},
			"due_date": schema.StringAttribute{
				Description: "Due day, as `YYYY-MM-DD`.",
				Optional:    true,
			},
		},
	}
}

func (r *projectResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *projectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *projectResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config projectModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Status) && !slices.Contains(projectStatuses, config.Status.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("status"),
			"Invalid project status",
			fmt.Sprintf("The status %q is not supported. Use one of %q.", config.Status.ValueString(), projectStatuses),
		)
	}
	if isKnown(config.Priority) && !slices.Contains(projectPriorities, config.Priority.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("priority"),
			"Invalid project priority",
			fmt.Sprintf("The priority %q is not supported. Use one of %q.", config.Priority.ValueString(), projectPriorities),
		)
	}
	if isKnown(config.LeadType) && !slices.Contains(projectLeadTypes, config.LeadType.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("lead_type"),
			"Invalid project lead type",
			fmt.Sprintf("The lead type %q is not supported. Use one of %q.", config.LeadType.ValueString(), projectLeadTypes),
		)
	}
	// A lead is a pair; only one half of it names nobody.
	if config.LeadType.IsNull() != config.LeadID.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("lead_id"),
			"Incomplete project lead",
			"The lead_type and lead_id attributes name the project lead together. Set both, or neither.",
		)
	}
}

func (r *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreateProjectRequest{
		Title:       plan.Title.ValueString(),
		Description: plan.Description.ValueStringPointer(),
		Icon:        plan.Icon.ValueStringPointer(),
		Status:      client.ProjectStatus(plan.Status.ValueString()),
		Priority:    client.ProjectPriority(plan.Priority.ValueString()),
		LeadType:    (*client.ProjectLeadType)(plan.LeadType.ValueStringPointer()),
		LeadID:      plan.LeadID.ValueStringPointer(),
		StartDate:   plan.StartDate.ValueStringPointer(),
		DueDate:     plan.DueDate.ValueStringPointer(),
	}
	project, err := r.client.Projects.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create project",
			fmt.Sprintf("Creating project %q in Multica failed: %s.", plan.Title.ValueString(), err),
		)
		return
	}

	applyProject(&plan, project)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *projectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state projectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	defaultDeletionProtectionIfNull(&state.DeletionProtection)

	id := client.ProjectID(state.ID.ValueString())
	project, err := r.client.Projects.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read project",
			fmt.Sprintf("Reading project %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}

	applyProject(&state, project)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *projectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The request is the whole planned project: an unset attribute is sent as
	// null, which clears it on the server.
	request := client.UpdateProjectRequest{
		Title:       plan.Title.ValueString(),
		Description: plan.Description.ValueStringPointer(),
		Icon:        plan.Icon.ValueStringPointer(),
		Status:      client.ProjectStatus(plan.Status.ValueString()),
		Priority:    client.ProjectPriority(plan.Priority.ValueString()),
		LeadType:    (*client.ProjectLeadType)(plan.LeadType.ValueStringPointer()),
		LeadID:      plan.LeadID.ValueStringPointer(),
		StartDate:   plan.StartDate.ValueStringPointer(),
		DueDate:     plan.DueDate.ValueStringPointer(),
	}

	id := client.ProjectID(state.ID.ValueString())
	project, err := r.client.Projects.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update project",
			fmt.Sprintf("Updating project %q in Multica failed: %s.", id, err),
		)
		return
	}

	applyProject(&plan, project)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *projectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state projectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	checkDeletionProtection(state.DeletionProtection, "project", state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.ProjectID(state.ID.ValueString())
	err := r.client.Projects.Delete(ctx, id)
	// A project already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete project",
			fmt.Sprintf("Deleting project %q in Multica failed: %s. Check that the token may delete the project.", id, err),
		)
	}
}

func (r *projectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// applyProject copies what the server returned into model.
func applyProject(model *projectModel, project *client.Project) {
	model.ID = types.StringValue(string(project.ID))
	model.Title = types.StringValue(project.Title)
	model.Description = types.StringPointerValue(project.Description)
	model.Icon = types.StringPointerValue(project.Icon)
	model.Status = types.StringValue(string(project.Status))
	model.Priority = types.StringValue(string(project.Priority))
	model.LeadType = types.StringPointerValue((*string)(project.LeadType))
	model.LeadID = types.StringPointerValue(project.LeadID)
	model.StartDate = types.StringPointerValue(project.StartDate)
	model.DueDate = types.StringPointerValue(project.DueDate)
}

// listProjects is the lister of multica_project.
func listProjects(ctx context.Context, c *client.Client) ([]listedObject, error) {
	projects, err := c.Projects.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, len(projects))
	for i, project := range projects {
		objects[i] = idObject(string(project.ID), project.Title)
	}
	return objects, nil
}
