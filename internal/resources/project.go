package resources

import (
	"context"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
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
	projectLeadTypes    = []string{string(client.ProjectLeadMember), string(client.ProjectLeadAgent)}
	projectVisibilities = []string{string(client.ProjectVisibilityWorkspace), string(client.ProjectVisibilityPrivate)}
	// projectLeadTypeChoices adds "", which removes the lead when lead_id is
	// "" too (see the lead_type description).
	projectLeadTypeChoices = append([]string{""}, projectLeadTypes...)
	// projectCheckinIntervals are the intervals the server accepts.
	// Upstream: IsValidProjectCheckinInterval in
	// server/internal/service/project_checkin.go.
	projectCheckinIntervals = []int64{1800, 3600, 14400, 86400}
)

var (
	_ resource.ResourceWithConfigure      = &projectResource{}
	_ resource.ResourceWithImportState    = &projectResource{}
	_ resource.ResourceWithIdentity       = &projectResource{}
	_ resource.ResourceWithValidateConfig = &projectResource{}
	_ resource.ResourceWithModifyPlan     = &projectResource{}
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
	Visibility         types.String `tfsdk:"visibility"`
	MemberIDs          types.Set    `tfsdk:"member_ids"`
	DeletionProtection types.Bool   `tfsdk:"deletion_protection"`
	WorkflowID         types.String `tfsdk:"workflow_id"`
	// WorkflowStatusMapping is the configuration's own; the server never
	// returns it.
	WorkflowStatusMapping types.Map `tfsdk:"workflow_status_mapping"`

	LeadAgentID            types.String `tfsdk:"lead_agent_id"`
	CheckinEnabled         types.Bool   `tfsdk:"checkin_enabled"`
	CheckinIntervalSeconds types.Int64  `tfsdk:"checkin_interval_seconds"`
}

func (r *projectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (r *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A project in the Multica workspace. Destroying the resource deletes the project, with its members, subscribers, saved views and project resources; " +
			"its issues and autopilots are kept and lose their project.\n\n" +
			"A `private` project is seen only by its members. Multica makes the user of the provider's token a member of a project it creates or makes private, " +
			"and makes a member lead a member too; the provider never removes either. " +
			"A token whose user is not a member reads the project as deleted.",
		Attributes: map[string]schema.Attribute{
			"deletion_protection": deletionProtectionAttribute("project"),
			"id":                  idAttribute("project"),
			"title": schema.StringAttribute{
				Description: "Name of the project.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Free-text description." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"icon": schema.StringAttribute{
				Description: "Emoji or short text shown next to the title." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status": schema.StringAttribute{
				Validators: []validator.String{stringvalidator.OneOf(projectStatuses...)},
				Description: "Where the project stands: `planned`, `in_progress`, `paused`, `completed` or `cancelled`." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; a new project is `planned`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"priority": schema.StringAttribute{
				Validators: []validator.String{stringvalidator.OneOf(projectPriorities...)},
				Description: "How urgent the project is: `urgent`, `high`, `medium`, `low` or `none`." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; a new project has `none`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"lead_type": schema.StringAttribute{
				Validators: []validator.String{stringvalidator.OneOf(projectLeadTypeChoices...)},
				Description: "What `lead_id` names: `member` or `agent`. Set together with `lead_id`." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` on both removes the lead.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"lead_id": schema.StringAttribute{
				Description: "UUID of the member or agent leading the project. Set together with `lead_type`. For a member, use `data.multica_workspace_member.user_id`." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` on both removes the lead.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"start_date": schema.StringAttribute{
				Description: "Start day, as `YYYY-MM-DD`." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"due_date": schema.StringAttribute{
				Description: "Due day, as `YYYY-MM-DD`." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"visibility": schema.StringAttribute{
				Validators: []validator.String{stringvalidator.OneOf(projectVisibilities...)},
				Description: "Who can see the project: `workspace` (every member) or `private` (its members only). " +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept; a new project is `workspace`. " +
					"Only a workspace owner or admin, or the member who manages the project's access, may change it.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"member_ids": schema.SetAttribute{
				Description: "Authoritative. User IDs of the members of a `private` project, as a whole set; use `data.multica_workspace_member.user_id`. Needs `visibility = \"private\"`. " +
					"The user of the provider's token and a member lead are members without being listed, and are only reported here when listed. " +
					"Left unset, the members on the server are not managed; `[]` removes every member the provider may remove.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"workflow_id": schema.StringAttribute{
				Description: "UUID of the issue workflow the project uses (`multica_issue_workflow.id`). " +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept; a new project uses the workspace's Default workflow; `\"\"` selects it, since it cannot be named by its ID. " +
					"Switching to a workflow that does not list a status the project's issues are on needs `workflow_status_mapping`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"workflow_status_mapping": schema.MapAttribute{
				Description: "Where to move the project's issues when `workflow_id` changes to a workflow that does not list a status they are on: that status key to the key of a status the new workflow lists. " +
					"The plan fails when such a status has no entry, so no issue moves unless named here. " +
					"Remove the attribute once the switch is applied, so a later switch does not move issues by an old entry.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"lead_agent_id": schema.StringAttribute{
				Description: "UUID of the Lead Agent, the agent that runs the project's chat. Separate from `lead_type` and `lead_id`, which name the person or agent responsible for the project. " +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` removes it, which archives the project's chat, cancels its running tasks and turns check-in off. " +
					"On Multica v0.17.1 through v0.17.3, the first Lead Agent creates the project chat. Only the user who set that lead can change it or its check-in settings, or attach a `chat_turn` autopilot. Other users get a 403. " +
					"From v0.17.4, each member has their own Lead Agent, chat and check-in. Applying the same configuration with different users' tokens sets a Lead Agent for each user. The second user's plan shows `lead_agent_id` being set even if the first user already set theirs. " +
					"The token user must be allowed to use the agent, and on a `private` project the agent's owner must be able to see the project. " +
					"Requires " + multicaV1Requirement + ".",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"checkin_enabled": schema.BoolAttribute{
				Description: "Whether the Lead Agent checks on the project on a schedule. `true` needs a Lead Agent. " +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept; a new project has it off. " +
					"Multica turns it off by itself when the project is archived, the Lead Agent is removed, the project has been idle for 5 days, or the owner of the project's chat loses access; " +
					"set to `true`, the next apply turns it back on. " +
					"On Multica v0.17.1 through v0.17.3, only the project chat owner can change it. From v0.17.4, it applies to the token user's own chat. Members who did not create the original chat must set their own Lead Agent before changing it. " +
					"Requires " + multicaV1Requirement + ".",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"checkin_interval_seconds": schema.Int64Attribute{
				Validators: []validator.Int64{int64validator.OneOf(projectCheckinIntervals...)},
				Description: "How often the Lead Agent checks on the project, in seconds: `1800`, `3600`, `14400` or `86400`. " +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept; a new project has `14400`. " +
					"On Multica v0.17.1 through v0.17.3, only the project chat owner can change it. From v0.17.4, it applies to the token user's own chat. Members who did not create the original chat must set their own Lead Agent before changing it. " +
					"Requires " + multicaV1Requirement + ".",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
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

	// Multica adds members only to a private project, and refuses new ones
	// on a workspace-visible project.
	if !config.MemberIDs.IsNull() && !config.Visibility.IsUnknown() && config.Visibility.ValueString() != string(client.ProjectVisibilityPrivate) {
		resp.Diagnostics.AddAttributeError(
			path.Root("member_ids"),
			"Project members need a private project",
			`Only a private project has members. Set visibility = "private", or leave member_ids unset.`,
		)
	}
	if !config.WorkflowStatusMapping.IsNull() && config.WorkflowID.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("workflow_status_mapping"),
			"Workflow status mapping without a workflow",
			"The workflow_status_mapping attribute only applies when workflow_id changes. Set workflow_id, or remove workflow_status_mapping.",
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
	// "" on both removes the lead; on one alone it names nobody.
	if isKnown(config.LeadType) && isKnown(config.LeadID) && (config.LeadType.ValueString() == "") != (config.LeadID.ValueString() == "") {
		resp.Diagnostics.AddAttributeError(
			path.Root("lead_id"),
			"Incomplete project lead",
			`Set lead_type and lead_id both to "" to remove the lead, or both to a lead.`,
		)
	}
}

// ModifyPlan rejects a Lead Agent or check-in the server cannot do, and plans
// checkin_enabled as unknown when the Lead Agent is removed. Then, for a
// known, changed workflow_id, it fails the plan when workflow_id names the
// Default workflow, which Multica stores as no workflow, or when the switch
// would move issues the configuration has not mapped.
func (r *projectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	r.checkLeadAgentSupported(ctx, req, resp)
	planCheckinOnLeadAgentRemoval(ctx, req, resp)
	if resp.Diagnostics.HasError() {
		return
	}
	var plan, state, config projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	creating := req.State.Raw.IsNull()
	if !creating {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	// A nil client is an unconfigured provider.
	if r.client == nil || !isKnown(config.WorkflowID) || (!creating && plan.WorkflowID.Equal(state.WorkflowID)) {
		return
	}

	if workflowID := config.WorkflowID.ValueString(); workflowID != "" {
		workflow, err := r.client.IssueWorkflows.Get(ctx, client.IssueWorkflowID(workflowID))
		if err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("workflow_id"),
				"Unable to read issue workflow",
				fmt.Sprintf("Reading issue workflow %q from Multica failed: %s.", workflowID, err),
			)
			return
		}
		if workflow.IsDefault {
			resp.Diagnostics.AddAttributeError(
				path.Root("workflow_id"),
				"Default workflow named by its ID",
				"Multica stores a project on the Default workflow as having no workflow, so its ID would never read back. Use workflow_id = \"\" for the Default workflow.",
			)
			return
		}
	}
	// A new project has no issues to move.
	if creating {
		return
	}

	request, diags := setWorkflowRequest(ctx, config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := client.ProjectID(state.ID.ValueString())
	mappingPlan, err := r.client.Projects.PlanSetWorkflow(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("workflow_id"),
			"Workflow switch refused",
			fmt.Sprintf("Checking the workflow switch of project %q with Multica failed: %s.", id, err),
		)
		return
	}
	checkStatusMapping(ctx, path.Root("workflow_status_mapping"), config.WorkflowStatusMapping, mappingPlan, &resp.Diagnostics)
}

func (r *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only what the configuration sets is sent; the server defaults the
	// rest. An empty lead or date means none, so it is not sent either.
	request := client.CreateProjectRequest{
		Title:       plan.Title.ValueString(),
		Description: config.Description.ValueStringPointer(),
		Icon:        config.Icon.ValueStringPointer(),
		Status:      client.ProjectStatus(config.Status.ValueString()),
		Priority:    client.ProjectPriority(config.Priority.ValueString()),
		LeadType:    (*client.ProjectLeadType)(nonEmptyPointer(config.LeadType)),
		LeadID:      nonEmptyPointer(config.LeadID),
		StartDate:   nonEmptyPointer(config.StartDate),
		DueDate:     nonEmptyPointer(config.DueDate),
		Visibility:  client.ProjectVisibility(plan.Visibility.ValueString()),
		WorkflowID:  (*client.IssueWorkflowID)(nonEmptyPointer(config.WorkflowID)),

		LeadAgentID:            (*client.AgentID)(nonEmptyPointer(config.LeadAgentID)),
		CheckinEnabled:         config.CheckinEnabled.ValueBoolPointer(),
		CheckinIntervalSeconds: config.CheckinIntervalSeconds.ValueInt64Pointer(),
	}
	listed, diags := memberIDsOf(ctx, plan.MemberIDs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	request.MemberIDs = listed
	project, err := r.client.Projects.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create project",
			fmt.Sprintf("Creating project %q in Multica failed: %s.", plan.Title.ValueString(), err),
		)
		return
	}

	// Save the project before reading its members, so a failed read leaves
	// it in state rather than orphaned.
	applyProject(&plan, project)
	listedSet := plan.MemberIDs
	plan.MemberIDs = types.SetNull(types.StringType)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
	if resp.Diagnostics.HasError() {
		return
	}

	plan.MemberIDs, diags = r.readMembers(ctx, project, listedSet)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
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
	members, diags := r.readMembers(ctx, project, state.MemberIDs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.MemberIDs = members
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *projectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := updateProjectRequest(plan, state, config)
	planned, diags := memberIDsOf(ctx, plan.MemberIDs)
	resp.Diagnostics.Append(diags...)
	current, diags := memberIDsOf(ctx, state.MemberIDs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The update adds members; it never removes one.
	request.MemberIDs = without(planned, current)

	// Built before the update, so an invalid workflow writes nothing.
	switchWorkflow := !config.WorkflowID.IsNull() && !plan.WorkflowID.Equal(state.WorkflowID)
	var switchRequest client.SetProjectWorkflowRequest
	if switchWorkflow {
		switchRequest, diags = setWorkflowRequest(ctx, config)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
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

	// The update request has no workflow; a switch is its own call.
	if switchWorkflow {
		switched, err := r.client.Projects.SetWorkflow(ctx, id, switchRequest)
		if err != nil {
			// The update landed: state records it, with the members and
			// workflow the project had.
			written := plan
			applyProject(&written, project)
			written.MemberIDs = state.MemberIDs
			resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
			resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: written.ID})...)
			resp.Diagnostics.AddError(
				"Unable to switch project workflow",
				fmt.Sprintf("Switching project %q to workflow %q failed: %s.", id, plan.WorkflowID.ValueString(), err),
			)
			return
		}
		project = switched
	}

	applyProject(&plan, project)
	// Unmanaged members are neither removed nor re-read: the plan holds the
	// prior state, and a lead change can make the server's list differ.
	if config.MemberIDs.IsNull() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
		return
	}
	removeErr := r.removeUnplannedMembers(ctx, project, planned)
	// Whether or not every removal landed, state records the members the
	// server now holds.
	members, diags := r.readMembers(ctx, project, plan.MemberIDs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		// The update landed: state records it, with the members the
		// project had.
		members = state.MemberIDs
	}
	plan.MemberIDs = members
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
	if removeErr != nil {
		resp.Diagnostics.AddError(
			"Unable to remove project member",
			fmt.Sprintf("Removing a member from project %q failed: %s.", id, removeErr),
		)
	}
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

// checkLeadAgentSupported rejects lead_agent_id and the check-in attributes
// on a server that cannot do them, and check-in without a Lead Agent, which
// the server refuses.
func (r *projectResource) checkLeadAgentSupported(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var config, plan projectModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var settings []multicaV1Setting
	if !config.LeadAgentID.IsNull() {
		settings = append(settings, multicaV1Setting{path.Root("lead_agent_id"), "lead_agent_id"})
	}
	if !config.CheckinEnabled.IsNull() {
		settings = append(settings, multicaV1Setting{path.Root("checkin_enabled"), "checkin_enabled"})
	}
	if !config.CheckinIntervalSeconds.IsNull() {
		settings = append(settings, multicaV1Setting{path.Root("checkin_interval_seconds"), "checkin_interval_seconds"})
	}
	checkMulticaV1Supported(ctx, r.client, settings, &resp.Diagnostics)
	if resp.Diagnostics.HasError() || !config.CheckinEnabled.ValueBool() {
		return
	}
	// Unset, the planned Lead Agent is the one in state, and a new project
	// has none.
	unsetOnCreate := req.State.Raw.IsNull() && config.LeadAgentID.IsNull()
	if unsetOnCreate || (isKnown(plan.LeadAgentID) && plan.LeadAgentID.ValueString() == "") {
		resp.Diagnostics.AddAttributeError(
			path.Root("checkin_enabled"),
			"Check-in needs a Lead Agent",
			"The Lead Agent does the check-in, and the project has none. Set lead_agent_id, or remove checkin_enabled.",
		)
	}
}

// planCheckinOnLeadAgentRemoval plans checkin_enabled as unknown when it is
// unset and the Lead Agent is removed: the server then turns check-in off, so
// the value from the state would not survive the apply.
func planCheckinOnLeadAgentRemoval(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() {
		return
	}
	var config, plan, state projectModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !config.CheckinEnabled.IsNull() {
		return
	}
	// An unknown Lead Agent may turn out to be "", which removes it too.
	if plan.LeadAgentID.ValueString() == "" && !plan.LeadAgentID.Equal(state.LeadAgentID) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("checkin_enabled"), types.BoolUnknown())...)
	}
}

// applyProject copies what the server returned into model.
func applyProject(model *projectModel, project *client.Project) {
	model.ID = types.StringValue(string(project.ID))
	model.Title = types.StringValue(project.Title)
	// A text, lead or date the project does not have is stored as "", the
	// value that clears it, so a configuration holding "" plans no change.
	model.Description = types.StringValue(stringOrEmpty(project.Description))
	model.Icon = types.StringValue(stringOrEmpty(project.Icon))
	model.Status = types.StringValue(string(project.Status))
	model.Priority = types.StringValue(string(project.Priority))
	model.LeadType = types.StringValue(stringOrEmpty((*string)(project.LeadType)))
	model.LeadID = types.StringValue(stringOrEmpty(project.LeadID))
	model.StartDate = types.StringValue(stringOrEmpty(project.StartDate))
	model.DueDate = types.StringValue(stringOrEmpty(project.DueDate))
	model.Visibility = types.StringValue(string(project.Visibility))
	// The Default workflow is stored as "", the value that picks it.
	model.WorkflowID = types.StringValue(stringOrEmpty((*string)(project.WorkflowID)))
	model.LeadAgentID = types.StringValue(stringOrEmpty((*string)(project.LeadAgentID)))
	// Null from a server older than ProjectLeadAgentSince.
	model.CheckinEnabled = types.BoolPointerValue(project.CheckinEnabled)
	model.CheckinIntervalSeconds = types.Int64PointerValue(project.CheckinIntervalSeconds)
}

// updateProjectRequest is the update plan and config ask for, without the
// members, which Update adds from the plan and state.
func updateProjectRequest(plan, state, config projectModel) client.UpdateProjectRequest {
	// The title is always sent; an optional attribute only when the
	// configuration sets it, so the server keeps a value set in Multica.
	// An empty date clears it on the server.
	title := plan.Title.ValueString()
	request := client.UpdateProjectRequest{
		Title:       &title,
		Description: config.Description.ValueStringPointer(),
		Icon:        config.Icon.ValueStringPointer(),
		Status:      (*client.ProjectStatus)(config.Status.ValueStringPointer()),
		Priority:    (*client.ProjectPriority)(config.Priority.ValueStringPointer()),
		StartDate:   config.StartDate.ValueStringPointer(),
		DueDate:     config.DueDate.ValueStringPointer(),
		Visibility:  client.ProjectVisibility(config.Visibility.ValueString()),
	}
	// ValidateConfig makes lead_type and lead_id both set or both unset,
	// and both empty or both not.
	switch {
	case config.LeadID.IsNull():
		// Unmanaged: the server keeps its lead.
	case config.LeadID.ValueString() == "":
		request.ClearLead = true
	default:
		request.LeadType = (*client.ProjectLeadType)(config.LeadType.ValueStringPointer())
		request.LeadID = config.LeadID.ValueStringPointer()
	}
	// These three are sent only when they change: the server refuses them,
	// changed or not, from anyone but the owner of the project's chat, and a
	// check-in field restarts the wait for the next check-in. An unset one
	// differs from state too, but its pointer is nil, so it is not sent.
	if !config.LeadAgentID.Equal(state.LeadAgentID) {
		request.LeadAgentID = (*client.AgentID)(config.LeadAgentID.ValueStringPointer())
	}
	if !config.CheckinEnabled.Equal(state.CheckinEnabled) {
		request.CheckinEnabled = config.CheckinEnabled.ValueBoolPointer()
	}
	if !config.CheckinIntervalSeconds.Equal(state.CheckinIntervalSeconds) {
		request.CheckinIntervalSeconds = config.CheckinIntervalSeconds.ValueInt64Pointer()
	}
	return request
}

// setWorkflowRequest is the workflow switch config asks for, with the
// status mapping only as the configuration writes it.
func setWorkflowRequest(ctx context.Context, config projectModel) (client.SetProjectWorkflowRequest, diag.Diagnostics) {
	request := client.SetProjectWorkflowRequest{
		WorkflowID: (*client.IssueWorkflowID)(nonEmptyPointer(config.WorkflowID)),
	}
	if config.WorkflowStatusMapping.IsNull() {
		return request, nil
	}
	diags := config.WorkflowStatusMapping.ElementsAs(ctx, &request.StatusMapping, false)
	return request, diags
}

// readMembers returns the project's members as member_ids. listed is the
// member_ids the reader asked for, from the plan or the prior state.
//
// Exception to tf-attrs §2: Multica makes the token's user and a member lead
// members by itself, so they are reported only when listed. Otherwise a
// configuration that leaves them out would plan to remove them on every apply.
func (r *projectResource) readMembers(ctx context.Context, project *client.Project, listed types.Set) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics
	null := types.SetNull(types.StringType)
	members, err := r.client.Projects.ListMembers(ctx, project.ID)
	if err != nil {
		diags.AddError(
			"Unable to read project members",
			fmt.Sprintf("Reading the members of project %q from Multica failed: %s.", project.ID, err),
		)
		return null, diags
	}
	wanted, listDiags := memberIDsOf(ctx, listed)
	diags.Append(listDiags...)
	if diags.HasError() {
		return null, diags
	}

	reported := members
	// Only an unlisted member can be hidden; without one, skip /api/me.
	if len(without(members, wanted)) > 0 {
		implicit, err := r.implicitMembers(ctx, project)
		if err != nil {
			diags.AddError(
				"Unable to read project members",
				fmt.Sprintf("Reading the user of the provider's token failed: %s.", err),
			)
			return null, diags
		}
		reported = without(members, without(implicit, wanted))
	}
	// Empty, not nil: a nil slice would make a null set.
	if reported == nil {
		reported = []client.MemberID{}
	}
	value, setDiags := types.SetValueFrom(ctx, types.StringType, reported)
	diags.Append(setDiags...)
	return value, diags
}

// implicitMembers returns the members Multica keeps by itself: the token's
// user and a member lead.
func (r *projectResource) implicitMembers(ctx context.Context, project *client.Project) ([]client.MemberID, error) {
	user, err := r.client.Users.GetCurrentID(ctx)
	if err != nil {
		return nil, err
	}
	implicit := []client.MemberID{user}
	if project.LeadType != nil && *project.LeadType == client.ProjectLeadMember && project.LeadID != nil {
		implicit = append(implicit, client.MemberID(*project.LeadID))
	}
	return implicit, nil
}

// removeUnplannedMembers removes every member of the project the server
// holds that is neither planned nor kept by Multica itself, and stops at the
// first failure. It works from the server's list, not prior state, so a
// former lead that state never reported is removed too.
func (r *projectResource) removeUnplannedMembers(ctx context.Context, project *client.Project, planned []client.MemberID) error {
	members, err := r.client.Projects.ListMembers(ctx, project.ID)
	if err != nil {
		return err
	}
	unplanned := without(members, planned)
	// Without an unplanned member, skip /api/me.
	if len(unplanned) == 0 {
		return nil
	}
	implicit, err := r.implicitMembers(ctx, project)
	if err != nil {
		return err
	}
	for _, member := range without(unplanned, implicit) {
		err := r.client.Projects.RemoveMember(ctx, project.ID, member)
		// A member already gone is what the removal wants.
		if err != nil && !client.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// memberIDsOf returns the IDs in a member_ids value; none when it is null
// or unknown.
func memberIDsOf(ctx context.Context, value types.Set) ([]client.MemberID, diag.Diagnostics) {
	if !isKnown(value) {
		return nil, nil
	}
	var ids []client.MemberID
	diags := value.ElementsAs(ctx, &ids, false)
	return ids, diags
}

// without returns the IDs of ids that are not in drop.
func without(ids, drop []client.MemberID) []client.MemberID {
	var kept []client.MemberID
	for _, id := range ids {
		if !slices.Contains(drop, id) {
			kept = append(kept, id)
		}
	}
	return kept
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
