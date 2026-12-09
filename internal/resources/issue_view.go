package resources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// issueViewNameMaxLength is the longest view name the server accepts, in
// characters.
const issueViewNameMaxLength = 80

var (
	// issueViewScopeTypes are the scopes the resource manages. The server
	// also has client.IssueViewScopeMy, a view of the token user's own
	// issues, which only makes sense for a person.
	issueViewScopeTypes = []string{string(client.IssueViewScopeWorkspace), string(client.IssueViewScopeProject)}
	// issueViewScopeVariants narrow a workspace or project view to the
	// issues assigned to members or to agents.
	issueViewScopeVariants = []string{string(client.IssueViewScopeMembers), string(client.IssueViewScopeAgents)}
	issueViewVisibilities  = []string{string(client.IssueViewWorkspace), string(client.IssueViewPrivate)}
)

var (
	_ resource.ResourceWithConfigure      = &issueViewResource{}
	_ resource.ResourceWithImportState    = &issueViewResource{}
	_ resource.ResourceWithIdentity       = &issueViewResource{}
	_ resource.ResourceWithValidateConfig = &issueViewResource{}
)

// NewIssueViewResource returns the multica_issue_view resource.
func NewIssueViewResource() resource.Resource {
	return &issueViewResource{}
}

// NewIssueViewListResource returns the multica_issue_view list resource,
// which finds the workspace's objects for `terraform query`.
func NewIssueViewListResource() list.ListResource {
	return newListResource(&issueViewResource{}, listIssueViews)
}

// issueViewResource manages one saved issue view.
type issueViewResource struct {
	client *client.Client
}

// issueViewModel maps the multica_issue_view schema.
type issueViewModel struct {
	ID                types.String         `tfsdk:"id"`
	Name              types.String         `tfsdk:"name"`
	ScopeType         types.String         `tfsdk:"scope_type"`
	ScopeID           types.String         `tfsdk:"scope_id"`
	ScopeVariant      types.String         `tfsdk:"scope_variant"`
	Visibility        types.String         `tfsdk:"visibility"`
	DefinitionVersion types.Int64          `tfsdk:"definition_version"`
	Query             jsontypes.Normalized `tfsdk:"query"`
	Display           jsontypes.Normalized `tfsdk:"display"`
	OwnerID           types.String         `tfsdk:"owner_id"`
	Revision          types.Int64          `tfsdk:"revision"`
}

func (r *issueViewResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_issue_view"
}

func (r *issueViewResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A saved issue view: a filter over the workspace's issues and the layout it opens in, such as a board per project or a triage list. " +
			"The view belongs to the user of the provider's token. A `private` view is visible to that user only, so a token of another user reads it as deleted. " +
			"An edit made in the app to `name` or `query` shows in the next plan as a change back to the configuration; when the view changed after the plan, the apply fails instead of overwriting it. " +
			"Destroying the view deletes it for everyone who uses it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the view. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name, 1 to 80 characters.",
				Required:    true,
			},
			"scope_type": schema.StringAttribute{
				MarkdownDescription: "Which issues the view starts from: `workspace` (all of them) or `project` (one project's, set `scope_id`). Changing it replaces the view.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"scope_id": schema.StringAttribute{
				MarkdownDescription: "UUID of the project, required when `scope_type` is `project` and not allowed otherwise. Changing it replaces the view.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"scope_variant": schema.StringAttribute{
				MarkdownDescription: "Narrows the view to issues assigned to `members` or to `agents`. Unset shows all.",
				Optional:            true,
			},
			"visibility": schema.StringAttribute{
				MarkdownDescription: "`workspace` shares the view with every member; `private` keeps it to the user of the provider's token. " +
					"Left unset, Terraform does not manage it, so a visibility set in Multica is kept; a new view is `workspace`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"definition_version": schema.Int64Attribute{
				MarkdownDescription: "Format `query` and `display` are written in, `1` (the default) on current Multica servers. Changing it replaces the view, since Multica refuses to rewrite a view in another format.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(1),
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"query": schema.StringAttribute{
				CustomType: jsontypes.NormalizedType{},
				MarkdownDescription: "The filter, as a JSON object. Use `jsonencode` to write it. Multica stores it as is; the app reads it in the format of `definition_version`. " +
					"The easiest way to get one is to build the view in the app and import it.",
				Required: true,
			},
			"display": schema.StringAttribute{
				CustomType: jsontypes.NormalizedType{},
				MarkdownDescription: "Layout, grouping and columns the view opens in, as a JSON object. Use `jsonencode` to write it. " +
					"Left unset, Terraform does not manage it, so a layout saved in Multica is kept; a new view has `{}`, the app's default layout, and `jsonencode({})` resets it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"owner_id": schema.StringAttribute{
				Description: "UUID of the user who owns the view: the user of the token that created it.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"revision": schema.Int64Attribute{
				Description: "The server's revision counter, increased by every saved change.",
				Computed:    true,
			},
		},
	}
}

func (r *issueViewResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *issueViewResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *issueViewResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config issueViewModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Name) {
		if length := utf8.RuneCountInString(config.Name.ValueString()); length < 1 || length > issueViewNameMaxLength {
			resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid view name",
				fmt.Sprintf("The name is %d characters long. Multica accepts 1 to %d.", length, issueViewNameMaxLength))
		}
	}
	checkOneOf(config.ScopeType, "scope_type", issueViewScopeTypes,
		"A `my` view shows one person's own issues; create it in the app.", &resp.Diagnostics)
	checkOneOf(config.ScopeVariant, "scope_variant", issueViewScopeVariants,
		"Leave scope_variant out to show all issues.", &resp.Diagnostics)
	checkOneOf(config.Visibility, "visibility", issueViewVisibilities, "", &resp.Diagnostics)
	if isKnown(config.DefinitionVersion) && config.DefinitionVersion.ValueInt64() < 1 {
		resp.Diagnostics.AddAttributeError(path.Root("definition_version"), "Invalid definition_version",
			fmt.Sprintf("definition_version is %d. Multica numbers formats from 1.", config.DefinitionVersion.ValueInt64()))
	}
	checkJSONObject(config.Query.StringValue, "query", &resp.Diagnostics)
	checkJSONObject(config.Display.StringValue, "display", &resp.Diagnostics)

	// Multica ignores scope_id outside a project view, which would never
	// match state, and refuses a project view without one.
	if !isKnown(config.ScopeType) || config.ScopeID.IsUnknown() {
		return
	}
	isProject := config.ScopeType.ValueString() == string(client.IssueViewScopeProject)
	if isProject && config.ScopeID.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("scope_id"), "Missing scope_id",
			"A view with scope_type = \"project\" needs scope_id, the UUID of the project.")
	}
	if !isProject && !config.ScopeID.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("scope_id"), "Unused scope_id",
			fmt.Sprintf("scope_id names a project, which only a view with scope_type = \"project\" has. Remove it, or set scope_type to project (it is %q).", config.ScopeType.ValueString()))
	}
}

func (r *issueViewResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan issueViewModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var config issueViewModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Left unset, visibility and display are created with the values the
	// app gives a new view; the request has no way to leave them out.
	visibility := client.IssueViewWorkspace
	if !config.Visibility.IsNull() {
		visibility = client.IssueViewVisibility(config.Visibility.ValueString())
	}
	display := "{}"
	if !config.Display.IsNull() {
		display = config.Display.ValueString()
	}
	request := client.CreateIssueViewRequest{
		Name:              plan.Name.ValueString(),
		ScopeType:         client.IssueViewScopeType(plan.ScopeType.ValueString()),
		ScopeID:           (*client.ProjectID)(plan.ScopeID.ValueStringPointer()),
		ScopeVariant:      (*client.IssueViewScopeVariant)(plan.ScopeVariant.ValueStringPointer()),
		Visibility:        visibility,
		DefinitionVersion: plan.DefinitionVersion.ValueInt64(),
		Query:             json.RawMessage(plan.Query.ValueString()),
		Display:           json.RawMessage(display),
	}
	view, err := r.client.IssueViews.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create issue view",
			fmt.Sprintf("Creating issue view %q in Multica failed: %s. Check that scope_id names a project of the workspace and that definition_version is one the server knows.", request.Name, err),
		)
		return
	}

	applyIssueView(&plan, view)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *issueViewResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state issueViewModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.IssueViewID(state.ID.ValueString())
	view, err := r.client.IssueViews.Get(ctx, id)
	// Multica answers 404 also for another user's private view.
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read issue view",
			fmt.Sprintf("Reading issue view %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}

	applyIssueView(&state, view)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *issueViewResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config issueViewModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Left unset, visibility and display are not sent, so the server keeps
	// what was set in Multica.
	var display json.RawMessage
	if !config.Display.IsNull() {
		display = json.RawMessage(config.Display.ValueString())
	}
	id := client.IssueViewID(state.ID.ValueString())
	// An empty scope_variant clears it, as nil would leave it unchanged.
	scopeVariant := client.IssueViewScopeVariant(plan.ScopeVariant.ValueString())
	request := client.UpdateIssueViewRequest{
		Name:              plan.Name.ValueStringPointer(),
		Visibility:        (*client.IssueViewVisibility)(config.Visibility.ValueStringPointer()),
		ScopeVariant:      &scopeVariant,
		Query:             json.RawMessage(plan.Query.ValueString()),
		Display:           display,
		ExpectedRevision:  state.Revision.ValueInt64(),
		DefinitionVersion: state.DefinitionVersion.ValueInt64Pointer(),
	}
	view, err := r.client.IssueViews.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update issue view",
			fmt.Sprintf("Updating issue view %q in Multica failed: %s. A conflict means someone edited the view after the plan; run the plan again to see their change.", id, err),
		)
		return
	}

	applyIssueView(&plan, view)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *issueViewResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state issueViewModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.IssueViewID(state.ID.ValueString())
	err := r.client.IssueViews.Delete(ctx, id)
	// A view already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete issue view",
			fmt.Sprintf("Deleting issue view %q in Multica failed: %s. Only the owner, or a workspace admin for a shared view, can delete it.", id, err),
		)
	}
}

func (r *issueViewResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// applyIssueView copies what the server returned into model. query and
// display keep what model holds while they mean the same document, since
// the server reorders keys and drops whitespace.
func applyIssueView(model *issueViewModel, view *client.IssueView) {
	model.ID = types.StringValue(string(view.ID))
	model.Name = types.StringValue(view.Name)
	model.ScopeType = types.StringValue(string(view.ScopeType))
	model.ScopeID = types.StringPointerValue((*string)(view.ScopeID))
	model.ScopeVariant = types.StringPointerValue((*string)(view.ScopeVariant))
	model.Visibility = types.StringValue(string(view.Visibility))
	model.DefinitionVersion = types.Int64Value(view.DefinitionVersion)
	model.Query = jsonObjectValue(view.Query)
	model.Display = jsonObjectValue(view.Display)
	model.OwnerID = types.StringValue(string(view.OwnerID))
	model.Revision = types.Int64Value(view.Revision)
}

// jsonObjectValue is the attribute for a JSON document the server returned, in
// the form jsonencode writes it, sorted keys and no whitespace. The server orders keys
// its own way, so after an import its text would differ from a configured
// jsonencode of the same document, and the plan would show a change. A
// document that means the same as state keeps state's text through the
// type's semantic equality.
func jsonObjectValue(returned json.RawMessage) jsontypes.Normalized {
	decoder := json.NewDecoder(bytes.NewReader(returned))
	// Numbers stay as written, not rounded through float64.
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		return jsontypes.NewNormalizedValue(string(bytes.TrimSpace(returned)))
	}
	canonical, err := json.Marshal(document)
	if err != nil {
		return jsontypes.NewNormalizedValue(string(bytes.TrimSpace(returned)))
	}
	return jsontypes.NewNormalizedValue(string(canonical))
}

// checkOneOf reports an error on attribute when value is set and not one of
// allowed. hint, when not empty, ends the message.
func checkOneOf(value types.String, attribute string, allowed []string, hint string, diags *diag.Diagnostics) {
	if !isKnown(value) || slices.Contains(allowed, value.ValueString()) {
		return
	}
	message := fmt.Sprintf("%s is %q. Multica accepts %q.", attribute, value.ValueString(), allowed)
	if hint != "" {
		message += " " + hint
	}
	diags.AddAttributeError(path.Root(attribute), "Invalid "+attribute, message)
}

// checkJSONObject reports an error on attribute when value is set and not a
// JSON object, which is all Multica stores for a view's query and display.
func checkJSONObject(value types.String, attribute string, diags *diag.Diagnostics) {
	if !isKnown(value) {
		return
	}
	var object map[string]json.RawMessage
	if json.Unmarshal([]byte(value.ValueString()), &object) != nil || object == nil {
		diags.AddAttributeError(path.Root(attribute), "Invalid "+attribute,
			fmt.Sprintf("%s is not a JSON object. Write it with jsonencode of an object, for example jsonencode({}).", attribute))
	}
}

// listIssueViews is the lister of multica_issue_view. It leaves out `my`
// views, which the resource does not manage.
func listIssueViews(ctx context.Context, c *client.Client) ([]listedObject, error) {
	views, err := c.IssueViews.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, 0, len(views))
	for _, view := range views {
		if slices.Contains(issueViewScopeTypes, string(view.ScopeType)) {
			objects = append(objects, idObject(string(view.ID), view.Name))
		}
	}
	return objects, nil
}
