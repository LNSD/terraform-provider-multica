package resources

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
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

// The values the server accepts for an issue status's category and icon.
var (
	issueStatusCategories = []string{
		string(client.IssueStatusUnstarted), string(client.IssueStatusStarted), string(client.IssueStatusDone), string(client.IssueStatusClosed),
	}
	// The default icon is "", which is also accepted.
	issueStatusIcons = []string{
		string(client.IssueStatusIconDefault), string(client.IssueStatusIconDotted), string(client.IssueStatusIconCircle), string(client.IssueStatusIconHalf),
		string(client.IssueStatusIconThreeQuarters), string(client.IssueStatusIconCheck), string(client.IssueStatusIconSlash), string(client.IssueStatusIconCross),
	}
)

// The limits Multica puts on an issue status, in characters. Upstream: literals
// in server/internal/handler/issue_status.go.
const (
	issueStatusNameMaxLength        = 64
	issueStatusDescriptionMaxLength = 256
)

// issueStatusDefaultColor is the color the Multica web app preselects for a
// new status. The server requires one.
const issueStatusDefaultColor = "#3b82f6"

var (
	_ resource.ResourceWithConfigure      = &issueStatusResource{}
	_ resource.ResourceWithImportState    = &issueStatusResource{}
	_ resource.ResourceWithIdentity       = &issueStatusResource{}
	_ resource.ResourceWithValidateConfig = &issueStatusResource{}
)

// NewIssueStatusResource returns the multica_issue_status resource.
func NewIssueStatusResource() resource.Resource {
	return &issueStatusResource{}
}

// NewIssueStatusListResource returns the multica_issue_status list resource, which finds the
// workspace's objects for `terraform query`.
func NewIssueStatusListResource() list.ListResource {
	return newListResource(&issueStatusResource{}, listIssueStatuses)
}

// issueStatusResource manages one custom status of the workspace's issue
// status catalog.
type issueStatusResource struct {
	client *client.Client
}

// issueStatusModel maps the multica_issue_status schema.
type issueStatusModel struct {
	ID          types.String `tfsdk:"id"`
	Key         types.String `tfsdk:"key"`
	Name        types.String `tfsdk:"name"`
	Category    types.String `tfsdk:"category"`
	Description types.String `tfsdk:"description"`
	Color       types.String `tfsdk:"color"`
	Icon        types.String `tfsdk:"icon"`
}

func (r *issueStatusResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_issue_status"
}

func (r *issueStatusResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A custom issue status in the Multica workspace. Destroying it archives it: Multica refuses while any issue has the status or a workflow other than the workspace's Default workflow lists it, and the provider never moves issues off it. Archiving also removes it from the Default workflow. Built-in statuses cannot be managed.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("status"),
			"key": schema.StringAttribute{
				Description: "Key that issues and workflows refer to the status by. Multica derives it from the name on create, avoiding every key in use, archived statuses included, and never changes it.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name, unique among the workspace's active statuses. 1 to 64 characters.",
				Required:    true,
			},
			"category": schema.StringAttribute{
				Validators:  []validator.String{stringvalidator.OneOf(issueStatusCategories...)},
				Description: "Lifecycle category: `unstarted`, `started`, `done` or `closed`. Changing it replaces the status, which fails while any issue has the status.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Description:   "Free-text summary, at most 256 characters. Left unset, Terraform does not manage it and a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"color": schema.StringAttribute{
				Description: "Color as lower-case hex. Created as `" + issueStatusDefaultColor + "` when unset. " +
					"Left unset, Terraform does not manage it afterwards and a change made in Multica is kept.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"icon": schema.StringAttribute{
				Validators: []validator.String{stringvalidator.OneOf(issueStatusIcons...)},
				Description: "Shape: `dotted`, `circle`, `half`, `three_quarters`, `check`, `slash` or `cross`. `\"\"` shows the category's default shape. " +
					"Left unset, it is created with the default shape, then Terraform does not manage it and a change made in Multica is kept.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *issueStatusResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *issueStatusResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *issueStatusResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config issueStatusModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Name) {
		name := config.Name.ValueString()
		if hasSurroundingSpace(name) {
			resp.Diagnostics.AddAttributeError(
				path.Root("name"),
				"Invalid issue status name",
				fmt.Sprintf("The name %q starts or ends with whitespace, which Multica removes. Remove it from the configuration.", name),
			)
		} else if length := utf8.RuneCountInString(name); length < 1 || length > issueStatusNameMaxLength {
			resp.Diagnostics.AddAttributeError(
				path.Root("name"),
				"Invalid issue status name",
				fmt.Sprintf("The name is %d characters long. Use 1 to %d characters.", length, issueStatusNameMaxLength),
			)
		}
	}

	if isKnown(config.Description) && utf8.RuneCountInString(config.Description.ValueString()) > issueStatusDescriptionMaxLength {
		resp.Diagnostics.AddAttributeError(
			path.Root("description"),
			"Invalid issue status description",
			fmt.Sprintf("The description is longer than %d characters. Shorten it.", issueStatusDescriptionMaxLength),
		)
	}

	if isKnown(config.Color) && !hexColorPattern.MatchString(config.Color.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("color"),
			"Invalid issue status color",
			fmt.Sprintf("The color %q is not a lower-case hex color. Write it as \"#\" and six digits 0-9 or a-f, for example \"#3b82f6\".", config.Color.ValueString()),
		)
	}
}

func (r *issueStatusResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config issueStatusModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreateIssueStatusRequest{
		Name:        plan.Name.ValueString(),
		Description: config.Description.ValueString(),
		Category:    client.IssueStatusCategory(plan.Category.ValueString()),
		Color:       issueStatusDefaultColor,
		Icon:        client.IssueStatusIcon(config.Icon.ValueString()),
	}
	if !config.Color.IsNull() {
		request.Color = config.Color.ValueString()
	}
	status, err := r.client.IssueStatuses.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create issue status",
			fmt.Sprintf("Creating issue status %q in Multica failed: %s. Status names must be unique among active statuses, and only workspace owners and admins can create statuses.", plan.Name.ValueString(), err),
		)
		return
	}

	applyIssueStatus(&plan, status)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *issueStatusResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state issueStatusModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.IssueStatusID(state.ID.ValueString())
	status, err := r.client.IssueStatuses.GetActive(ctx, id)
	// Deleted or archived: an archived status is gone for good, it cannot be
	// restored or edited.
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read issue status",
			fmt.Sprintf("Reading issue status %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}
	if status.IsSystem {
		resp.Diagnostics.AddError(
			"Built-in issue status cannot be managed",
			fmt.Sprintf("The issue status %q (%s) is one of Multica's built-in statuses, which cannot be changed or archived. Refer to it by its key instead of managing it.", status.Name, status.Key),
		)
		return
	}

	applyIssueStatus(&state, status)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *issueStatusResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config issueStatusModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	// Left unset, description, color and icon are not sent and the server
	// keeps what the UI set.
	request := client.UpdateIssueStatusRequest{
		Name:        &name,
		Description: config.Description.ValueStringPointer(),
		Color:       config.Color.ValueStringPointer(),
		Icon:        (*client.IssueStatusIcon)(config.Icon.ValueStringPointer()),
	}

	id := client.IssueStatusID(state.ID.ValueString())
	status, err := r.client.IssueStatuses.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update issue status",
			fmt.Sprintf("Updating issue status %q in Multica failed: %s.", id, err),
		)
		return
	}

	applyIssueStatus(&plan, status)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *issueStatusResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state issueStatusModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.IssueStatusID(state.ID.ValueString())
	err := r.client.IssueStatuses.Archive(ctx, id)
	// A status already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to archive issue status",
			fmt.Sprintf("Archiving issue status %q (%s) in Multica failed: %s. Move its issues to another status, or remove it from its workflows, then apply again.", state.Name.ValueString(), state.Key.ValueString(), err),
		)
	}
}

func (r *issueStatusResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// applyIssueStatus copies what the server returned into model.
func applyIssueStatus(model *issueStatusModel, status *client.IssueStatus) {
	model.ID = types.StringValue(string(status.ID))
	model.Key = types.StringValue(status.Key)
	model.Name = types.StringValue(status.Name)
	model.Category = types.StringValue(string(status.LifecycleCategory()))
	model.Description = types.StringValue(status.Description)
	model.Color = types.StringValue(status.Color)
	model.Icon = types.StringValue(string(status.Icon))
}

// listIssueStatuses is the lister of multica_issue_status.
func listIssueStatuses(ctx context.Context, c *client.Client) ([]listedObject, error) {
	statuses, err := c.IssueStatuses.List(ctx)
	if err != nil {
		return nil, err
	}
	var objects []listedObject
	for _, status := range statuses {
		// Built-in statuses cannot be managed, and archived ones are gone.
		if !status.IsSystem && status.ArchivedAt == nil {
			objects = append(objects, idObject(string(status.ID), status.Name))
		}
	}
	return objects, nil
}
