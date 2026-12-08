package resources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure      = &workspaceAvatarResource{}
	_ resource.ResourceWithImportState    = &workspaceAvatarResource{}
	_ resource.ResourceWithIdentity       = &workspaceAvatarResource{}
	_ resource.ResourceWithValidateConfig = &workspaceAvatarResource{}
)

// NewWorkspaceAvatarResource returns the multica_workspace_avatar resource.
func NewWorkspaceAvatarResource() resource.Resource {
	return &workspaceAvatarResource{}
}

// workspaceAvatarResource manages the picture of the workspace the provider
// is configured for. The provider does not create workspaces, so the
// resource sets one attribute of an existing workspace, like multica_repos.
type workspaceAvatarResource struct {
	client *client.Client
}

// workspaceAvatarModel maps the multica_workspace_avatar schema.
type workspaceAvatarModel struct {
	ID        types.String `tfsdk:"id"`
	AvatarURL types.String `tfsdk:"avatar_url"`
}

func (r *workspaceAvatarResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workspace_avatar"
}

func (r *workspaceAvatarResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The picture of the Multica workspace. Declare it once per workspace. " +
			"Creating the resource fails when the workspace already shows another picture; import it first. " +
			"Destroying the resource clears the picture. Only workspace owners and admins may change it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the workspace. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"avatar_url": schema.StringAttribute{
				Description: "URL of the workspace's picture, for example the `url` of a `multica_file`. " +
					"Sensitive because a URL to a private upload carries its download signature.",
				Required:  true,
				Sensitive: true,
			},
		},
	}
}

func (r *workspaceAvatarResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *workspaceAvatarResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *workspaceAvatarResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config workspaceAvatarModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || !isKnown(config.AvatarURL) {
		return
	}
	// Multica trims the URL and treats an empty one as unset, so either
	// would never match the state. The value is sensitive, so it is not quoted.
	avatarURL := config.AvatarURL.ValueString()
	if avatarURL == "" || hasSurroundingSpace(avatarURL) {
		resp.Diagnostics.AddAttributeError(
			path.Root("avatar_url"),
			"Invalid avatar URL",
			"The avatar_url is empty or starts or ends with whitespace, which Multica removes. Destroy the resource to clear the picture, or remove the whitespace.",
		)
	}
}

func (r *workspaceAvatarResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan workspaceAvatarModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Setting the picture would replace one set outside Terraform without
	// showing it in the plan, and destroy would then clear it. Refuse rather
	// than lose it; importing brings it into the plan instead. A workspace
	// with no picture has nothing to lose, and one already showing the
	// configured picture loses nothing either.
	workspaceID := r.client.WorkspaceID()
	workspace, err := r.client.Workspaces.Get(ctx, workspaceID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read workspace avatar",
			fmt.Sprintf("Reading the avatar of workspace %q failed: %s. Check that the token can access the workspace.", workspaceID, err),
		)
		return
	}
	served := workspace.AvatarURL
	wanted := plan.AvatarURL.ValueString()
	if served != nil && *served != "" && *served != wanted && !client.IsServedAvatarURLFor(*served, wanted) {
		resp.Diagnostics.AddError(
			"Workspace already has an avatar",
			fmt.Sprintf("Workspace %q already has a picture that differs from the configuration, and creating the resource would replace it. "+
				"Import the existing picture first, then apply to change it:\n\n  terraform import multica_workspace_avatar.<name> %s", workspaceID, workspaceID),
		)
		return
	}

	resp.Diagnostics.Append(r.setAvatarURL(ctx, wanted)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plan.ID = types.StringValue(string(workspaceID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *workspaceAvatarResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state workspaceAvatarModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.checkWorkspace(state.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	workspaceID := r.client.WorkspaceID()
	workspace, err := r.client.Workspaces.Get(ctx, workspaceID)
	// The workspace itself is gone, and its picture with it.
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read workspace avatar",
			fmt.Sprintf("Reading the avatar of workspace %q failed: %s. Check that the token can access the workspace.", workspaceID, err),
		)
		return
	}

	// A picture cleared outside Terraform is gone, so the resource is too and
	// the next plan creates it again. On import there is no previous URL;
	// the served one is stored as it is.
	served := workspace.AvatarURL
	if served == nil || *served == "" {
		resp.State.RemoveResource(ctx)
		return
	}
	if state.AvatarURL.IsNull() || !client.IsServedAvatarURLFor(*served, state.AvatarURL.ValueString()) {
		state.AvatarURL = types.StringValue(*served)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *workspaceAvatarResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state workspaceAvatarModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.checkWorkspace(state.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.setAvatarURL(ctx, plan.AvatarURL.ValueString())...)
	if resp.Diagnostics.HasError() {
		return
	}

	plan.ID = state.ID
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *workspaceAvatarResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state workspaceAvatarModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.checkWorkspace(state.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.setAvatarURL(ctx, "")...)
}

func (r *workspaceAvatarResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// checkWorkspace reports an error when the state belongs to another workspace
// than the one the provider is configured for. Writing anyway would change
// the picture of the wrong workspace.
func (r *workspaceAvatarResource) checkWorkspace(stateID types.String) diag.Diagnostics {
	var diags diag.Diagnostics
	workspaceID := client.WorkspaceID(stateID.ValueString())
	if workspaceID != r.client.WorkspaceID() {
		diags.AddError(
			"Avatar of another workspace",
			fmt.Sprintf("The resource holds the avatar of workspace %q, but the provider is configured for workspace %q. Configure the provider for that workspace, or remove the resource from the state and import it with the provider's workspace ID.", workspaceID, r.client.WorkspaceID()),
		)
	}
	return diags
}

// setAvatarURL sets the workspace's picture. An empty avatarURL clears it.
func (r *workspaceAvatarResource) setAvatarURL(ctx context.Context, avatarURL string) diag.Diagnostics {
	var diags diag.Diagnostics
	if err := r.client.Workspaces.SetAvatarURL(ctx, avatarURL); err != nil {
		diags.AddError(
			"Unable to set workspace avatar",
			fmt.Sprintf("Setting the avatar of workspace %q failed: %s. Only workspace owners and admins may change it.", r.client.WorkspaceID(), err),
		)
	}
	return diags
}
