package resources

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// Limits of a workflow. Upstream: the Max* constants and DefaultName in
// server/internal/issueworkflow.
const (
	issueWorkflowMaxSteps             = 50
	issueWorkflowMaxNameRunes         = 64
	issueWorkflowMaxDescriptionRunes  = 256
	issueWorkflowMaxInstructionsRunes = 8000
	issueWorkflowDefaultName          = "Default"
)

// The statuses Multica puts in fixed places around a workflow's own steps,
// and the ones every workflow lists. Upstream: fixedHead, fixedTail and
// IsRequired in server/internal/issueworkflow.
var (
	issueWorkflowFixedHead = []string{"backlog", "todo"}
	issueWorkflowFixedTail = []string{"blocked", "done", "cancelled"}
	issueWorkflowRequired  = []string{"todo", "done", "cancelled"}
	// Entering these statuses never hands an issue off. Upstream:
	// AcceptsHandoff.
	issueWorkflowNoHandoff = []string{"backlog", "done", "cancelled"}
)

// issueWorkflowHandlerTypes are the handler types a step may name; `none` is
// written by leaving handler unset. Multica also knows `creator`, but refuses
// it in a workflow.
var issueWorkflowHandlerTypes = []string{
	string(client.IssueWorkflowHandlerAgent), string(client.IssueWorkflowHandlerSquad),
	string(client.IssueWorkflowHandlerMember), string(client.IssueWorkflowHandlerProjectLead),
}

var (
	_ resource.ResourceWithConfigure      = &issueWorkflowResource{}
	_ resource.ResourceWithImportState    = &issueWorkflowResource{}
	_ resource.ResourceWithIdentity       = &issueWorkflowResource{}
	_ resource.ResourceWithValidateConfig = &issueWorkflowResource{}
	_ resource.ResourceWithModifyPlan     = &issueWorkflowResource{}
)

// NewIssueWorkflowResource returns the multica_issue_workflow resource.
func NewIssueWorkflowResource() resource.Resource {
	return &issueWorkflowResource{}
}

// NewIssueWorkflowListResource returns the multica_issue_workflow list
// resource, which finds the workspace's objects for `terraform query`.
func NewIssueWorkflowListResource() list.ListResource {
	return newListResource(&issueWorkflowResource{}, listIssueWorkflows)
}

// issueWorkflowResource manages one issue workflow other than the
// workspace's Default workflow.
type issueWorkflowResource struct {
	client *client.Client
}

// issueWorkflowModel maps the multica_issue_workflow schema.
type issueWorkflowModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	// Steps is a list of issueWorkflowStepModel.
	Steps types.List `tfsdk:"steps"`
	// StatusMapping is the configuration's own; the server never returns it.
	StatusMapping types.Map `tfsdk:"status_mapping"`
}

// issueWorkflowStepModel maps one element of the steps list. An attribute
// the server returns as "" is null here, so the configuration leaves it
// unset.
type issueWorkflowStepModel struct {
	StatusKey types.String `tfsdk:"status_key"`
	// Handler is an issueWorkflowHandlerModel, null for handler type `none`.
	Handler       types.Object `tfsdk:"handler"`
	Instructions  types.String `tfsdk:"instructions"`
	NextStatusKey types.String `tfsdk:"next_status_key"`
	BackStatusKey types.String `tfsdk:"back_status_key"`
}

// issueWorkflowHandlerModel maps a step's handler.
type issueWorkflowHandlerModel struct {
	Type types.String `tfsdk:"type"`
	ID   types.String `tfsdk:"id"`
}

var issueWorkflowHandlerType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"type": types.StringType,
	"id":   types.StringType,
}}

var issueWorkflowStepType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"status_key":      types.StringType,
	"handler":         issueWorkflowHandlerType,
	"instructions":    types.StringType,
	"next_status_key": types.StringType,
	"back_status_key": types.StringType,
}}

func (r *issueWorkflowResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_issue_workflow"
}

func (r *issueWorkflowResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An issue workflow in the Multica workspace: the statuses a project's board uses, in order, and per status who an issue entering it is handed to. " +
			"When an issue enters a status, Multica assigns it to that step's handler and starts the handler's run with the step's instructions, " +
			"and refuses any status the workflow does not list. A project picks its workflow with `multica_project.workflow_id`.\n\n" +
			"The workspace's Default workflow cannot be managed or imported; read it with the `multica_issue_workflow` data source.\n\n" +
			"Destroying the resource deletes the workflow. Multica refuses while a project uses it; it moves no issue.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the workflow. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name, unique among the workspace's workflows. 1 to 64 characters; `Default` is reserved.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description:   "Free-text summary, at most 256 characters. Left unset, Terraform does not manage it and a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"steps": schema.ListNestedAttribute{
				MarkdownDescription: "The workflow's statuses in board order, as a whole list; at most 50. " +
					"Write the list exactly as Multica stores it: `todo`, `done` and `cancelled` must be listed, and the built-in statuses take fixed places, " +
					"`backlog` (optional) and `todo` first, then the workflow's own statuses, then `blocked` (optional), `done` and `cancelled`. " +
					"A list Multica would rewrite fails the plan. " +
					"Leaving out a status that issues of a project using the workflow are on needs `status_mapping`.",
				Required: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"status_key": schema.StringAttribute{
							Description: "Key of the status, a built-in key such as `todo` or `multica_issue_status.key`.",
							Required:    true,
						},
						"handler": schema.SingleNestedAttribute{
							MarkdownDescription: "Who an issue entering the status is assigned to. Left unset, nobody: the issue keeps its assignee. " +
								"`backlog`, `done` and `cancelled` take no handler.",
							Optional: true,
							Attributes: map[string]schema.Attribute{
								"type": schema.StringAttribute{
									Description: "One of `agent`, `squad`, `member` or `project_lead` (the lead of the issue's project).",
									Required:    true,
								},
								"id": schema.StringAttribute{
									Description: "UUID of the agent, squad or member (`multica_member.user_id`). Required for those types, not allowed for `project_lead`.",
									Optional:    true,
								},
							},
						},
						"instructions": schema.StringAttribute{
							Description: "What the handler's run is told to do, at most 8000 characters. Needs a handler. Multica trims whitespace around it, so write it without; `trimspace()` helps with a heredoc.",
							Optional:    true,
						},
						"next_status_key": schema.StringAttribute{
							Description: "Key of another status of this workflow the handler moves the issue to when done.",
							Optional:    true,
						},
						"back_status_key": schema.StringAttribute{
							Description: "Key of another status of this workflow the handler moves the issue back to.",
							Optional:    true,
						},
					},
				},
			},
			"status_mapping": schema.MapAttribute{
				MarkdownDescription: "Where to move issues when a change to `steps` leaves out a status they are on: the left-out status key to the key of a status the new `steps` list. " +
					"The plan fails when a left-out status that issues of a project using the workflow are on has no entry, so no issue moves unless named here. " +
					"Multica only reads entries for the statuses that need one. Remove the attribute once the change is applied, so a later change does not move issues by an old entry.",
				ElementType: types.StringType,
				Optional:    true,
			},
		},
	}
}

func (r *issueWorkflowResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *issueWorkflowResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *issueWorkflowResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config issueWorkflowModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Name) {
		name := config.Name.ValueString()
		switch length := utf8.RuneCountInString(name); {
		case hasSurroundingSpace(name):
			resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid issue workflow name",
				fmt.Sprintf("The name %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", name))
		case length < 1 || length > issueWorkflowMaxNameRunes:
			resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid issue workflow name",
				fmt.Sprintf("The name is %d characters long. Use 1 to %d characters.", length, issueWorkflowMaxNameRunes))
		case strings.EqualFold(name, issueWorkflowDefaultName):
			resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid issue workflow name",
				fmt.Sprintf("The name %q is reserved for the workspace's Default workflow. Choose another name.", name))
		}
	}

	if isKnown(config.Description) {
		description := config.Description.ValueString()
		if hasSurroundingSpace(description) {
			resp.Diagnostics.AddAttributeError(path.Root("description"), "Invalid issue workflow description",
				"The description starts or ends with whitespace, which Multica removes. Remove it from the configuration.")
		} else if utf8.RuneCountInString(description) > issueWorkflowMaxDescriptionRunes {
			resp.Diagnostics.AddAttributeError(path.Root("description"), "Invalid issue workflow description",
				fmt.Sprintf("The description is longer than %d characters. Shorten it.", issueWorkflowMaxDescriptionRunes))
		}
	}

	if !isKnown(config.Steps) {
		return
	}
	var steps []issueWorkflowStepModel
	resp.Diagnostics.Append(config.Steps.ElementsAs(ctx, &steps, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validateIssueWorkflowSteps(ctx, steps)...)
}

// ModifyPlan checks a change of steps against the server's dry run, so a
// change that would move issues the configuration has not mapped fails the
// plan rather than the apply. It runs only when every step value is known.
func (r *issueWorkflowResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// A new workflow has no projects, so its steps move no issue.
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state issueWorkflowModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.Steps.Equal(state.Steps) || !req.Plan.Raw.IsFullyKnown() {
		return
	}

	// The dry run checks the whole planned workflow, so it takes the
	// planned description, not only a configured one.
	request, diags := issueWorkflowWriteRequest(ctx, plan, plan.Description)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := client.IssueWorkflowID(state.ID.ValueString())
	mappingPlan, err := r.client.IssueWorkflows.PlanUpdate(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("steps"), "Workflow change refused",
			fmt.Sprintf("Checking the change of workflow %q with Multica failed: %s.", plan.Name.ValueString(), err))
		return
	}
	resp.Diagnostics.Append(checkStatusMapping(ctx, path.Root("status_mapping"), plan.StatusMapping, mappingPlan)...)
}

func (r *issueWorkflowResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config issueWorkflowModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, diags := issueWorkflowWriteRequest(ctx, plan, config.Description)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	workflow, err := r.client.IssueWorkflows.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create issue workflow",
			fmt.Sprintf("Creating issue workflow %q in Multica failed: %s. Workflow names must be unique, and every status and handler must exist.", plan.Name.ValueString(), err))
		return
	}

	resp.Diagnostics.Append(applyIssueWorkflow(ctx, &plan, workflow)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *issueWorkflowResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state issueWorkflowModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.IssueWorkflowID(state.ID.ValueString())
	workflow, err := r.client.IssueWorkflows.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read issue workflow",
			fmt.Sprintf("Reading issue workflow %q from Multica failed: %s. Check that the token can access the workspace.", id, err))
		return
	}
	if workflow.IsDefault {
		resp.Diagnostics.AddError("Default workflow cannot be managed",
			fmt.Sprintf("The issue workflow %q is the workspace's Default workflow, which this resource does not manage. Read it with the multica_issue_workflow data source instead.", id))
		return
	}

	resp.Diagnostics.Append(applyIssueWorkflow(ctx, &state, workflow)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *issueWorkflowResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config issueWorkflowModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, diags := issueWorkflowWriteRequest(ctx, plan, config.Description)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The mapping is sent only as the configuration writes it.
	if !config.StatusMapping.IsNull() {
		resp.Diagnostics.Append(config.StatusMapping.ElementsAs(ctx, &request.StatusMapping, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	id := client.IssueWorkflowID(state.ID.ValueString())
	workflow, err := r.client.IssueWorkflows.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update issue workflow",
			fmt.Sprintf("Updating issue workflow %q in Multica failed: %s.", id, err))
		return
	}

	resp.Diagnostics.Append(applyIssueWorkflow(ctx, &plan, workflow)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *issueWorkflowResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state issueWorkflowModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.IssueWorkflowID(state.ID.ValueString())
	err := r.client.IssueWorkflows.Delete(ctx, id)
	// A workflow already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete issue workflow",
			fmt.Sprintf("Deleting issue workflow %q in Multica failed: %s. Switch the projects using it to another workflow, then apply again.", state.Name.ValueString(), err))
	}
}

func (r *issueWorkflowResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// validateIssueWorkflowSteps rejects a step list Multica would refuse or
// rewrite. Each step is checked on its own first; the order of the list only
// once every key is known.
func validateIssueWorkflowSteps(ctx context.Context, steps []issueWorkflowStepModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if len(steps) > issueWorkflowMaxSteps {
		diags.AddAttributeError(path.Root("steps"), "Too many workflow steps",
			fmt.Sprintf("The workflow lists %d statuses. Multica allows at most %d.", len(steps), issueWorkflowMaxSteps))
	}

	var keys []string
	allKeysKnown := true
	for _, step := range steps {
		if isKnown(step.StatusKey) {
			keys = append(keys, step.StatusKey.ValueString())
		} else {
			allKeysKnown = false
		}
	}

	for i, step := range steps {
		diags.Append(validateIssueWorkflowStep(ctx, path.Root("steps").AtListIndex(i), step, keys, allKeysKnown)...)
	}
	if !allKeysKnown || diags.HasError() {
		return diags
	}

	for i, key := range keys {
		if slices.Index(keys, key) != i {
			diags.AddAttributeError(path.Root("steps").AtListIndex(i).AtName("status_key"), "Repeated workflow status",
				fmt.Sprintf("The status %q is listed more than once. List each status once.", key))
			return diags
		}
	}
	arranged := arrangeIssueWorkflowKeys(keys)
	if !slices.Equal(keys, arranged) {
		diags.AddAttributeError(path.Root("steps"), "Workflow steps not in Multica's order",
			fmt.Sprintf("Multica would store these steps as %q, not %q: every workflow lists todo, done and cancelled, "+
				"and backlog, todo, blocked, done and cancelled take fixed places. Write the steps in the stored order, so the plan matches what Multica holds.", arranged, keys))
	}
	return diags
}

// validateIssueWorkflowStep checks one step. keys are the known status keys
// of the whole list; allKeysKnown says whether they are all of them.
func validateIssueWorkflowStep(ctx context.Context, at path.Path, step issueWorkflowStepModel, keys []string, allKeysKnown bool) diag.Diagnostics {
	var diags diag.Diagnostics
	statusKey := step.StatusKey.ValueString()

	if isKnown(step.StatusKey) && (statusKey == "" || hasSurroundingSpace(statusKey)) {
		diags.AddAttributeError(at.AtName("status_key"), "Invalid workflow status key",
			fmt.Sprintf("The status key %q is empty or starts or ends with whitespace. Use the key of a status, such as \"todo\" or multica_issue_status.key.", statusKey))
	}

	handsOff := !step.Handler.IsNull()
	if isKnown(step.Handler) {
		var handler issueWorkflowHandlerModel
		diags.Append(step.Handler.As(ctx, &handler, basetypes.ObjectAsOptions{})...)
		if diags.HasError() {
			return diags
		}
		diags.Append(validateIssueWorkflowHandler(at.AtName("handler"), handler)...)
	}
	if handsOff && isKnown(step.StatusKey) && slices.Contains(issueWorkflowNoHandoff, statusKey) {
		diags.AddAttributeError(at.AtName("handler"), "Status takes no handler",
			fmt.Sprintf("Entering %q never hands an issue off. Remove the handler from this step.", statusKey))
	}

	if isKnown(step.Instructions) {
		instructions := step.Instructions.ValueString()
		switch {
		case !handsOff:
			diags.AddAttributeError(at.AtName("instructions"), "Instructions need a handler",
				"Multica drops the instructions of a step without a handler. Set a handler, or remove the instructions.")
		case instructions == "" || hasSurroundingSpace(instructions):
			diags.AddAttributeError(at.AtName("instructions"), "Invalid workflow instructions",
				"The instructions are empty or start or end with whitespace, which Multica removes. Remove the whitespace, for example with trimspace(), or leave instructions unset.")
		case utf8.RuneCountInString(instructions) > issueWorkflowMaxInstructionsRunes:
			diags.AddAttributeError(at.AtName("instructions"), "Invalid workflow instructions",
				fmt.Sprintf("The instructions are longer than %d characters. Shorten them.", issueWorkflowMaxInstructionsRunes))
		}
	}

	// A reference can only be checked against the whole list.
	if !allKeysKnown || !isKnown(step.StatusKey) {
		return diags
	}
	references := []struct {
		name  string
		value types.String
	}{
		{"next_status_key", step.NextStatusKey},
		{"back_status_key", step.BackStatusKey},
	}
	for _, reference := range references {
		if !isKnown(reference.value) {
			continue
		}
		key := reference.value.ValueString()
		if key == statusKey || !slices.Contains(keys, key) {
			diags.AddAttributeError(at.AtName(reference.name), "Invalid workflow status reference",
				fmt.Sprintf("%q is not another status of this workflow. Name the key of another step, or leave %s unset.", key, reference.name))
		}
	}
	return diags
}

// validateIssueWorkflowHandler checks a handler's type and that id is set
// exactly for the types that name someone.
func validateIssueWorkflowHandler(at path.Path, handler issueWorkflowHandlerModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if !isKnown(handler.Type) {
		return diags
	}
	handlerType := handler.Type.ValueString()
	if !slices.Contains(issueWorkflowHandlerTypes, handlerType) {
		diags.AddAttributeError(at.AtName("type"), "Invalid workflow handler type",
			fmt.Sprintf("The handler type %q is not supported. Use one of %q, or leave handler unset for no handoff.", handlerType, issueWorkflowHandlerTypes))
		return diags
	}
	namesSomeone := handlerType != string(client.IssueWorkflowHandlerProjectLead)
	switch {
	case namesSomeone && handler.ID.IsNull():
		diags.AddAttributeError(at.AtName("id"), "Missing workflow handler ID",
			fmt.Sprintf("A %s handler needs the id of the %s.", handlerType, handlerType))
	case namesSomeone && isKnown(handler.ID) && handler.ID.ValueString() == "":
		diags.AddAttributeError(at.AtName("id"), "Missing workflow handler ID",
			fmt.Sprintf("The id is empty. Set the id of the %s.", handlerType))
	case !namesSomeone && !handler.ID.IsNull():
		diags.AddAttributeError(at.AtName("id"), "Unexpected workflow handler ID",
			"A project_lead handler is the lead of the issue's project and takes no id. Remove the id.")
	}
	return diags
}

// arrangeIssueWorkflowKeys returns keys in the order Multica stores them:
// backlog and todo first, the workflow's own statuses, then blocked, done
// and cancelled, with todo, done and cancelled added when missing. It
// mirrors Arrange in server/internal/issueworkflow, so a configuration can
// be checked against it.
func arrangeIssueWorkflowKeys(keys []string) []string {
	var middle []string
	for _, key := range keys {
		if !slices.Contains(issueWorkflowFixedHead, key) && !slices.Contains(issueWorkflowFixedTail, key) {
			middle = append(middle, key)
		}
	}
	var arranged []string
	placeFixed := func(fixed []string) {
		for _, key := range fixed {
			if slices.Contains(keys, key) || slices.Contains(issueWorkflowRequired, key) {
				arranged = append(arranged, key)
			}
		}
	}
	placeFixed(issueWorkflowFixedHead)
	arranged = append(arranged, middle...)
	placeFixed(issueWorkflowFixedTail)
	return arranged
}

// issueWorkflowWriteRequest builds the create or update body from model.
// sentDescription is sent only when not null, so an unset description is kept.
func issueWorkflowWriteRequest(ctx context.Context, model issueWorkflowModel, sentDescription types.String) (client.IssueWorkflowWriteRequest, diag.Diagnostics) {
	request := client.IssueWorkflowWriteRequest{
		Name:        model.Name.ValueString(),
		Description: sentDescription.ValueStringPointer(),
	}
	var steps []issueWorkflowStepModel
	diags := model.Steps.ElementsAs(ctx, &steps, false)
	if diags.HasError() {
		return request, diags
	}
	for _, step := range steps {
		written := client.IssueWorkflowStep{
			StatusKey:     step.StatusKey.ValueString(),
			Handler:       client.IssueWorkflowHandler{Type: client.IssueWorkflowHandlerNone},
			Instructions:  step.Instructions.ValueString(),
			NextStatusKey: step.NextStatusKey.ValueString(),
			BackStatusKey: step.BackStatusKey.ValueString(),
		}
		if !step.Handler.IsNull() {
			var handler issueWorkflowHandlerModel
			diags.Append(step.Handler.As(ctx, &handler, basetypes.ObjectAsOptions{})...)
			if diags.HasError() {
				return request, diags
			}
			written.Handler = client.IssueWorkflowHandler{
				Type: client.IssueWorkflowHandlerType(handler.Type.ValueString()),
				ID:   handler.ID.ValueString(),
			}
		}
		request.Steps = append(request.Steps, written)
	}
	return request, diags
}

// applyIssueWorkflow copies what the server returned into model. A step
// value the server returns as "", and handler type `none`, become null.
func applyIssueWorkflow(ctx context.Context, model *issueWorkflowModel, workflow *client.IssueWorkflow) diag.Diagnostics {
	model.ID = types.StringValue(string(workflow.ID))
	model.Name = types.StringValue(workflow.Name)
	model.Description = types.StringValue(workflow.Description)
	steps, diags := issueWorkflowStepsValue(ctx, workflow.Steps)
	model.Steps = steps
	return diags
}

// issueWorkflowStepsValue returns steps as a steps attribute value.
func issueWorkflowStepsValue(ctx context.Context, steps []client.IssueWorkflowStep) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	models := make([]issueWorkflowStepModel, len(steps))
	for i, step := range steps {
		handler := types.ObjectNull(issueWorkflowHandlerType.AttrTypes)
		if step.Handler.Type != client.IssueWorkflowHandlerNone {
			value, handlerDiags := types.ObjectValueFrom(ctx, issueWorkflowHandlerType.AttrTypes, issueWorkflowHandlerModel{
				Type: types.StringValue(string(step.Handler.Type)),
				ID:   nonEmptyString(&step.Handler.ID),
			})
			diags.Append(handlerDiags...)
			handler = value
		}
		models[i] = issueWorkflowStepModel{
			StatusKey:     types.StringValue(step.StatusKey),
			Handler:       handler,
			Instructions:  nonEmptyString(&step.Instructions),
			NextStatusKey: nonEmptyString(&step.NextStatusKey),
			BackStatusKey: nonEmptyString(&step.BackStatusKey),
		}
	}
	value, listDiags := types.ListValueFrom(ctx, issueWorkflowStepType, models)
	diags.Append(listDiags...)
	return value, diags
}

// listIssueWorkflows is the lister of multica_issue_workflow.
func listIssueWorkflows(ctx context.Context, c *client.Client) ([]listedObject, error) {
	workflows, err := c.IssueWorkflows.List(ctx)
	if err != nil {
		return nil, err
	}
	var objects []listedObject
	for _, workflow := range workflows {
		// The Default workflow cannot be managed.
		if !workflow.IsDefault {
			objects = append(objects, idObject(string(workflow.ID), workflow.Name))
		}
	}
	return objects, nil
}
