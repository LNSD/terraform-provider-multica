package resources

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// The limits Multica puts on a quick action, in characters. Upstream:
// maxQuickActionNameLen, maxQuickActionDescriptionLen, maxQuickActionPromptLen.
const (
	quickActionNameMaxLength        = 32
	quickActionDescriptionMaxLength = 200
	quickActionPromptMaxLength      = 4000
)

var (
	quickActionAssigneeTypes = []string{string(client.QuickActionAssigneeAgent), string(client.QuickActionAssigneeSquad)}
	quickActionVisibilities  = []string{string(client.QuickActionPublic), string(client.QuickActionPrivate)}
	quickActionStatuses      = []string{string(client.QuickActionActive), string(client.QuickActionArchived)}

	// quickActionTemplatePattern and quickActionMentionPattern are what
	// Multica refuses in a prompt: template variables, and mentions that
	// would call or notify someone besides the assignee. Upstream:
	// quickActionTemplateTokenRe, quickActionSideEffectMentionRe.
	quickActionTemplatePattern = regexp.MustCompile(`\{\{[^}]*\}\}`)
	quickActionMentionPattern  = regexp.MustCompile(`mention://(agent|squad|member|all)/`)
)

var (
	_ resource.ResourceWithConfigure      = &quickActionResource{}
	_ resource.ResourceWithImportState    = &quickActionResource{}
	_ resource.ResourceWithIdentity       = &quickActionResource{}
	_ resource.ResourceWithValidateConfig = &quickActionResource{}
)

// NewQuickActionResource returns the multica_quick_action resource.
func NewQuickActionResource() resource.Resource {
	return &quickActionResource{}
}

// NewQuickActionListResource returns the multica_quick_action list
// resource, which finds the workspace's objects for `terraform query`.
func NewQuickActionListResource() list.ListResource {
	return newListResource(&quickActionResource{}, listQuickActions)
}

// quickActionResource manages one issue quick action.
type quickActionResource struct {
	client *client.Client
}

// quickActionModel maps the multica_quick_action schema.
type quickActionModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	Prompt       types.String `tfsdk:"prompt"`
	AssigneeType types.String `tfsdk:"assignee_type"`
	AssigneeID   types.String `tfsdk:"assignee_id"`
	Visibility   types.String `tfsdk:"visibility"`
	Status       types.String `tfsdk:"status"`
}

func (r *quickActionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_quick_action"
}

func (r *quickActionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An issue quick action: a saved prompt that a member runs on an issue from the app, which posts the prompt as a comment calling the agent or squad it names. " +
			"The action belongs to the user of the provider's token. A `public` action needs that user to be a workspace owner or admin, and an assignee every member may invoke " +
			"(an agent, or a squad's leader, with `invocation_targets = [{ type = \"workspace\" }]`). A workspace holds at most 30 active actions. " +
			"Destroying the action deletes it for everyone; comments it already posted stay.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the action. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name shown in the issue sidebar, 1 to 32 characters.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Short description, at most 200 characters. " +
					"Left unset, Terraform does not manage it, so a description written in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"prompt": schema.StringAttribute{
				MarkdownDescription: "Text posted, as is, in the comment that calls the assignee; at most 4000 characters. " +
					"Multica refuses template variables (`{{...}}`) and mentions of an agent, squad or member; a link to an issue is fine. " +
					"Multica removes leading and trailing whitespace; a heredoc's final newline shows no change, except once after an import, as an update that changes nothing on the server.",
				Required: true,
			},
			"assignee_type": schema.StringAttribute{
				MarkdownDescription: "What `assignee_id` names: `agent` or `squad`. A squad runs on its leader.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf(quickActionAssigneeTypes...)},
			},
			"assignee_id": schema.StringAttribute{
				Description: "UUID of the agent or squad the action calls.",
				Required:    true,
			},
			"visibility": schema.StringAttribute{
				MarkdownDescription: "`public` shows the action to every member; `private` keeps it to the user of the provider's token, and another token reads it as deleted. " +
					"Left unset, Terraform does not manage it, so a visibility set in Multica is kept; a new action is `public`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators:    []validator.String{stringvalidator.OneOf(quickActionVisibilities...)},
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "`active` or `archived`, which hides the action from the issue sidebar and does not count towards the limit of 30. " +
					"Left unset, Terraform does not manage it, so an action archived in Multica stays archived; a new action is `active`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators:    []validator.String{stringvalidator.OneOf(quickActionStatuses...)},
			},
		},
	}
}

func (r *quickActionResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *quickActionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *quickActionResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config quickActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Multica trims name and description, so surrounding whitespace would
	// never match state.
	if isKnown(config.Name) {
		name := config.Name.ValueString()
		if length := utf8.RuneCountInString(name); length < 1 || length > quickActionNameMaxLength {
			resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid quick action name",
				fmt.Sprintf("The name is %d characters long. Multica accepts 1 to %d.", length, quickActionNameMaxLength))
		}
		if hasSurroundingSpace(name) {
			resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid quick action name",
				"The name starts or ends with whitespace, which Multica removes. Remove the whitespace.")
		}
	}
	if isKnown(config.Description) {
		description := config.Description.ValueString()
		if length := utf8.RuneCountInString(description); length > quickActionDescriptionMaxLength {
			resp.Diagnostics.AddAttributeError(path.Root("description"), "Invalid quick action description",
				fmt.Sprintf("The description is %d characters long. Multica accepts at most %d; set \"\" for none.", length, quickActionDescriptionMaxLength))
		}
		if hasSurroundingSpace(description) {
			resp.Diagnostics.AddAttributeError(path.Root("description"), "Invalid quick action description",
				"The description starts or ends with whitespace, which Multica removes. Remove the whitespace.")
		}
	}
	if isKnown(config.Prompt) {
		checkQuickActionPrompt(config.Prompt.ValueString(), &resp.Diagnostics)
	}
}

// checkQuickActionPrompt reports what Multica would refuse in a prompt.
func checkQuickActionPrompt(prompt string, diags *diag.Diagnostics) {
	trimmed := strings.TrimSpace(prompt)
	if length := utf8.RuneCountInString(trimmed); length < 1 || length > quickActionPromptMaxLength {
		diags.AddAttributeError(path.Root("prompt"), "Invalid quick action prompt",
			fmt.Sprintf("Without its surrounding whitespace the prompt is %d characters long. Multica accepts 1 to %d.", length, quickActionPromptMaxLength))
	}
	if token := quickActionTemplatePattern.FindString(trimmed); token != "" {
		diags.AddAttributeError(path.Root("prompt"), "Template variable in quick action prompt",
			fmt.Sprintf("The prompt holds %s. Multica posts the prompt as is and refuses template variables; the agent already reads the issue.", token))
	}
	if quickActionMentionPattern.MatchString(trimmed) {
		diags.AddAttributeError(path.Root("prompt"), "Mention in quick action prompt",
			"The prompt mentions an agent, squad or member. Multica refuses it, since every run would call or notify them besides the assignee; a link to an issue is fine.")
	}
}

func (r *quickActionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config quickActionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An unset description or visibility is sent as "": Multica creates the
	// action with no description, and public.
	request := client.CreateQuickActionRequest{
		Name:         config.Name.ValueString(),
		Description:  config.Description.ValueString(),
		AssigneeType: client.QuickActionAssigneeType(config.AssigneeType.ValueString()),
		AssigneeID:   config.AssigneeID.ValueString(),
		Prompt:       config.Prompt.ValueString(),
		Visibility:   client.QuickActionVisibility(config.Visibility.ValueString()),
	}
	action, err := r.client.QuickActions.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create quick action",
			fmt.Sprintf("Creating quick action %q in Multica failed: %s. A public action needs a workspace owner or admin token and an assignee every member may invoke; a workspace holds at most 30 active actions.", request.Name, err),
		)
		return
	}

	// Multica creates every action active; archiving it is a second call.
	configuredStatus := config.Status
	applyQuickAction(&plan, action)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
	if configuredStatus.IsNull() || configuredStatus.ValueString() == string(action.Status) {
		return
	}
	action, err = r.client.QuickActions.Update(ctx, action.ID, client.UpdateQuickActionRequest{Status: (*client.QuickActionStatus)(configuredStatus.ValueStringPointer())})
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to set quick action status",
			fmt.Sprintf("Quick action %q was created, but setting its status to %q failed: %s. Run apply again to retry.", plan.ID.ValueString(), configuredStatus.ValueString(), err),
		)
		return
	}
	applyQuickAction(&plan, action)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *quickActionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state quickActionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.QuickActionID(state.ID.ValueString())
	action, err := r.client.QuickActions.Get(ctx, id)
	// Not in the list: deleted, or another user's private action.
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read quick action",
			fmt.Sprintf("Reading quick action %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}
	applyQuickAction(&state, action)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *quickActionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, config, state quickActionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.QuickActionID(state.ID.ValueString())
	// An attribute unset in the configuration is nil, so Multica keeps it.
	// A configured "" description is sent, and clears it.
	request := client.UpdateQuickActionRequest{
		Name:         config.Name.ValueStringPointer(),
		Description:  config.Description.ValueStringPointer(),
		AssigneeType: (*client.QuickActionAssigneeType)(config.AssigneeType.ValueStringPointer()),
		AssigneeID:   config.AssigneeID.ValueStringPointer(),
		Prompt:       config.Prompt.ValueStringPointer(),
		Visibility:   (*client.QuickActionVisibility)(config.Visibility.ValueStringPointer()),
		Status:       (*client.QuickActionStatus)(config.Status.ValueStringPointer()),
	}
	action, err := r.client.QuickActions.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update quick action",
			fmt.Sprintf("Updating quick action %q in Multica failed: %s. A public action needs a workspace owner or admin token and an assignee every member may invoke.", id, err),
		)
		return
	}

	applyQuickAction(&plan, action)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *quickActionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state quickActionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.QuickActionID(state.ID.ValueString())
	err := r.client.QuickActions.Delete(ctx, id)
	// An action already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete quick action",
			fmt.Sprintf("Deleting quick action %q in Multica failed: %s. Only a workspace owner or admin can delete a public action, and only its creator a private one.", id, err),
		)
	}
}

func (r *quickActionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// applyQuickAction copies what the server returned into model. Multica
// trims the prompt: when the server's prompt equals the configured one
// without its surrounding whitespace, the configured one stays, so a
// heredoc's final newline shows no diff.
func applyQuickAction(model *quickActionModel, action *client.QuickAction) {
	model.ID = types.StringValue(string(action.ID))
	model.Name = types.StringValue(action.Name)
	// No description reads as "", so a configuration holding "" converges.
	model.Description = types.StringValue(action.Description)
	if !isKnown(model.Prompt) || strings.TrimSpace(model.Prompt.ValueString()) != action.Prompt {
		model.Prompt = types.StringValue(action.Prompt)
	}
	model.AssigneeType = types.StringValue(string(action.AssigneeType))
	model.AssigneeID = types.StringValue(action.AssigneeID)
	model.Visibility = types.StringValue(string(action.Visibility))
	model.Status = types.StringValue(string(action.Status))
}

// listQuickActions is the lister of multica_quick_action.
func listQuickActions(ctx context.Context, c *client.Client) ([]listedObject, error) {
	actions, err := c.QuickActions.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, len(actions))
	for i, action := range actions {
		objects[i] = idObject(string(action.ID), action.Name)
	}
	return objects, nil
}
