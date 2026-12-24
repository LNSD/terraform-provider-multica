package resources

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// issuePrefixPattern is what Multica accepts as an issue prefix once it has
// upper-cased it. Lower case is rejected here, so the state matches the
// configuration.
var issuePrefixPattern = regexp.MustCompile(`^[A-Z0-9]{1,10}$`)

// agentGitIdentityModes are the values the server accepts for
// agent_git_identity_mode.
var agentGitIdentityModes = []string{string(client.AgentGitIdentityModeBot), string(client.AgentGitIdentityModeHost)}

var (
	_ resource.ResourceWithConfigure      = &workspaceSettingsResource{}
	_ resource.ResourceWithImportState    = &workspaceSettingsResource{}
	_ resource.ResourceWithIdentity       = &workspaceSettingsResource{}
	_ resource.ResourceWithValidateConfig = &workspaceSettingsResource{}
)

// NewWorkspaceSettingsResource returns the multica_workspace_settings
// resource.
func NewWorkspaceSettingsResource() resource.Resource {
	return &workspaceSettingsResource{}
}

// workspaceSettingsResource manages the name, description, context, issue
// prefix and GitHub and pull-request switches of the workspace the provider
// is configured for. The provider does not create workspaces, so the
// resource adopts the existing one and, like multica_workspace_avatar, refuses
// to when a configured value differs from it. It never
// sends the repositories or the avatar, which the same request can carry.
type workspaceSettingsResource struct {
	client *client.Client
}

// workspaceSettingsModel maps the multica_workspace_settings schema.
type workspaceSettingsModel struct {
	ID                       types.String `tfsdk:"id"`
	Name                     types.String `tfsdk:"name"`
	Description              types.String `tfsdk:"description"`
	Context                  types.String `tfsdk:"context"`
	IssuePrefix              types.String `tfsdk:"issue_prefix"`
	GitHubEnabled            types.Bool   `tfsdk:"github_enabled"`
	GitHubPRSidebarEnabled   types.Bool   `tfsdk:"github_pr_sidebar_enabled"`
	GitHubAutoLinkPRsEnabled types.Bool   `tfsdk:"github_auto_link_prs_enabled"`
	CoAuthoredByEnabled      types.Bool   `tfsdk:"co_authored_by_enabled"`
	PRMergeStatus            types.String `tfsdk:"pr_merge_status"`
	AgentGitIdentityMode     types.String `tfsdk:"agent_git_identity_mode"`
}

func (r *workspaceSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workspace_settings"
}

func (r *workspaceSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keepState := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	keepBool := []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}
	flag := func(description string) schema.BoolAttribute {
		return schema.BoolAttribute{
			Description:   description + " Left unset, Terraform does not manage it, so a change made in Multica is kept. Defaults to `true` in Multica.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: keepBool,
		}
	}
	resp.Schema = schema.Schema{
		Description: "The name, description, agent context, issue prefix and GitHub and pull-request switches of the Multica workspace. Declare it once per workspace. " +
			"Creating the resource adopts the workspace, and fails when an attribute the configuration sets differs from what Multica holds: import the resource first, then apply to change it. An attribute left out is read, never written. " +
			"The switches are keys of the workspace's settings document, which Multica replaces whole: the provider reads it, changes only its own keys and sends every other key back unchanged. " +
			"Destroying the resource changes nothing in Multica. " +
			"Only workspace owners and admins may change it, with a personal access token: Multica refuses the task token of an agent run.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("workspace"),
			"name": schema.StringAttribute{
				Description:   "Display name of the workspace. Must not be empty or start or end with whitespace. Left unset, Terraform does not manage it, so a change made in Multica is kept.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepState,
			},
			"description": schema.StringAttribute{
				Description:   "Free-text summary of the workspace. Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepState,
			},
			"context": schema.StringAttribute{
				Description:   "Text every agent in the workspace receives with its instructions, stored as written. Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepState,
			},
			"issue_prefix": schema.StringAttribute{
				Description: "Prefix of every issue key, as `GAIA` in `GAIA-5`: 1 to 10 uppercase letters or digits. " +
					"Multica builds keys from the prefix when it reads them, so a change renames every issue at once and keeps its number: the old keys stop resolving, and a branch or pull request naming the old prefix no longer links to its issue. Setting the old prefix back restores them. " +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepState,
			},
			"github_enabled":               flag("GitHub master switch. When `false`, the other GitHub switches have no effect, but they keep the values shown here."),
			"github_pr_sidebar_enabled":    flag("Show the pull requests linked to an issue."),
			"github_auto_link_prs_enabled": flag("Link a pull request to the issues it names."),
			"co_authored_by_enabled":       flag("Add a `Co-authored-by` trailer to agents' commits. Read by the daemon."),
			"pr_merge_status": schema.StringAttribute{
				Description: "Key of the status an issue moves to when every pull request linked to it is merged, or `none` to leave the status alone. " +
					"Lowercase, without surrounding whitespace. Multica does not check the key on write; one that names no status acts as `none`. Left unset, Terraform does not manage it, so a change made in Multica is kept. Defaults to `done` in Multica.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepState,
			},
			"agent_git_identity_mode": schema.StringAttribute{
				Description: "Who agents' Git work is attributed to: `bot` or `host`. " +
					"With `bot`, agents' commits are authored as `<agent> (Multica)` through the Multica GitHub App, and the daemon asks agents to end every pull request body with an `Agent: … · Requested by: … · Issue: <key>` line. " +
					"With `host`, the Git identity and credentials of the machine the daemon runs on are used. " +
					"Multica reads a missing value as `host`, but creates new workspaces with `bot`. " +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepState,
				Validators:    []validator.String{stringvalidator.OneOf(agentGitIdentityModes...)},
			},
		},
	}
}

func (r *workspaceSettingsResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *workspaceSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *workspaceSettingsResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config workspaceSettingsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Multica trims the name and refuses an empty one.
	if name := config.Name.ValueString(); isKnown(config.Name) && (name == "" || hasSurroundingSpace(name)) {
		resp.Diagnostics.AddAttributeError(
			path.Root("name"),
			"Invalid workspace name",
			fmt.Sprintf("The name %q is empty or starts or ends with whitespace, which Multica refuses or removes. Set a non-empty name without surrounding whitespace.", name),
		)
	}
	if prefix := config.IssuePrefix.ValueString(); isKnown(config.IssuePrefix) && !issuePrefixPattern.MatchString(prefix) {
		resp.Diagnostics.AddAttributeError(
			path.Root("issue_prefix"),
			"Invalid issue prefix",
			fmt.Sprintf("The issue prefix %q is not 1 to 10 uppercase letters or digits, which Multica refuses or upper-cases.", prefix),
		)
	}
	// Multica stores the value as sent but reads it trimmed and lower-cased.
	if status := config.PRMergeStatus.ValueString(); isKnown(config.PRMergeStatus) && (status == "" || hasSurroundingSpace(status) || strings.ToLower(status) != status) {
		resp.Diagnostics.AddAttributeError(
			path.Root("pr_merge_status"),
			"Invalid pull request merge status",
			fmt.Sprintf("The pr_merge_status %q is empty, has upper-case letters or starts or ends with whitespace. Use a status key such as `done`, or `none`.", status),
		)
	}
}

func (r *workspaceSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var config workspaceSettingsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Writing here would replace values set outside Terraform without
	// showing them in the plan, and destroy cannot restore them. Adopt the
	// workspace only when it already matches; importing brings a different
	// value into the plan instead.
	workspaceID := r.client.WorkspaceID()
	workspace, err := r.client.Workspaces.Get(ctx, workspaceID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read workspace settings",
			fmt.Sprintf("Reading workspace %q failed: %s. Check the provider's workspace setting and that the token can access it.", workspaceID, err),
		)
		return
	}
	if workspaceUpdateFor(config, workspace) != nil {
		resp.Diagnostics.AddError(
			"Workspace settings differ from the configuration",
			fmt.Sprintf("Workspace %q holds settings that differ from the configuration, and creating the resource would replace them. "+
				"Import the existing settings first, then apply to change them:\n\n  terraform import multica_workspace_settings.<name> %s", workspaceID, workspaceID),
		)
		return
	}

	var state workspaceSettingsModel
	applyWorkspaceSettings(&state, workspace)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *workspaceSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state workspaceSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	checkStateWorkspace(r.client, state.ID, "the settings", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	workspaceID := r.client.WorkspaceID()
	workspace, err := r.client.Workspaces.Get(ctx, workspaceID)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read workspace settings",
			fmt.Sprintf("Reading workspace %q failed: %s. Check that the token can access the workspace.", workspaceID, err),
		)
		return
	}

	applyWorkspaceSettings(&state, workspace)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *workspaceSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var config, state workspaceSettingsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	checkStateWorkspace(r.client, state.ID, "the settings", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	workspace, diags := r.apply(ctx, config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	applyWorkspaceSettings(&state, workspace)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

// Delete only forgets the resource: a workspace always has a name and a
// prefix, and there is nothing to restore the other attributes to.
func (r *workspaceSettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state workspaceSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.AddWarning(
		"Workspace settings left unchanged in Multica",
		fmt.Sprintf("The settings of workspace %q are no longer managed by Terraform but keep their current values in Multica, because the workspace itself stays and its previous settings are not known. Change them in Multica if those values are no longer wanted.",
			state.ID.ValueString()),
	)
}

func (r *workspaceSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// apply reads the workspace, writes the configured attributes that differ
// from it, and returns the workspace Multica holds afterwards. When nothing
// differs it sends no write: a write of the name or the settings wakes every
// member's daemons.
func (r *workspaceSettingsResource) apply(ctx context.Context, config workspaceSettingsModel) (*client.Workspace, diag.Diagnostics) {
	var diags diag.Diagnostics
	workspaceID := r.client.WorkspaceID()
	// Terraform updates multica_system_wakeup in parallel, and its rule is
	// stored in the settings document this reads and writes back.
	unlock := r.client.Workspaces.LockSettings()
	defer unlock()
	current, err := r.client.Workspaces.Get(ctx, workspaceID)
	if err != nil {
		diags.AddError(
			"Unable to read workspace settings",
			fmt.Sprintf("Reading workspace %q failed: %s. Check the provider's workspace setting and that the token can access it.", workspaceID, err),
		)
		return nil, diags
	}
	update := workspaceUpdateFor(config, current)
	if update == nil {
		return current, diags
	}
	workspace, err := r.client.Workspaces.Update(ctx, *update)
	if err != nil {
		diags.AddError(
			"Unable to update workspace settings",
			fmt.Sprintf("Updating workspace %q failed: %s. Only workspace owners and admins may change it, and only with a personal access token, not an agent's task token.", workspaceID, err),
		)
	}
	return workspace, diags
}

// settingFlags pairs each boolean attribute with its settings key. The map
// lets the update and the read loop over the flags without naming each one.
func (m *workspaceSettingsModel) settingFlags() map[client.SettingFlag]*types.Bool {
	return map[client.SettingFlag]*types.Bool{
		client.SettingGitHubEnabled:            &m.GitHubEnabled,
		client.SettingGitHubPRSidebarEnabled:   &m.GitHubPRSidebarEnabled,
		client.SettingGitHubAutoLinkPRsEnabled: &m.GitHubAutoLinkPRsEnabled,
		client.SettingCoAuthoredByEnabled:      &m.CoAuthoredByEnabled,
	}
}

// workspaceUpdateFor returns the write that makes current match the
// attributes config sets, or nil when it already does. The settings document
// is current's, with only the configured keys that differ changed.
func workspaceUpdateFor(config workspaceSettingsModel, current *client.Workspace) *client.UpdateWorkspaceRequest {
	var update client.UpdateWorkspaceRequest
	changed := false
	if isKnown(config.Name) && config.Name.ValueString() != current.Name {
		name := config.Name.ValueString()
		update.Name = &name
		changed = true
	}
	if isKnown(config.Description) && config.Description.ValueString() != stringOrEmpty(current.Description) {
		description := config.Description.ValueString()
		update.Description = &description
		changed = true
	}
	if isKnown(config.Context) && config.Context.ValueString() != stringOrEmpty(current.Context) {
		agentContext := config.Context.ValueString()
		update.Context = &agentContext
		changed = true
	}
	if isKnown(config.IssuePrefix) && config.IssuePrefix.ValueString() != current.IssuePrefix {
		prefix := config.IssuePrefix.ValueString()
		update.IssuePrefix = &prefix
		changed = true
	}

	settings := current.Settings
	settingsChanged := false
	for key, value := range config.settingFlags() {
		if isKnown(*value) && value.ValueBool() != current.Settings.Flag(key) {
			settings = settings.WithFlag(key, value.ValueBool())
			settingsChanged = true
		}
	}
	if isKnown(config.PRMergeStatus) && config.PRMergeStatus.ValueString() != current.Settings.PRMergeStatus() {
		settings = settings.WithPRMergeStatus(config.PRMergeStatus.ValueString())
		settingsChanged = true
	}
	if isKnown(config.AgentGitIdentityMode) && config.AgentGitIdentityMode.ValueString() != string(current.Settings.AgentGitIdentityMode()) {
		settings = settings.WithAgentGitIdentityMode(client.AgentGitIdentityMode(config.AgentGitIdentityMode.ValueString()))
		settingsChanged = true
	}
	if settingsChanged {
		update.Settings = settings
		changed = true
	}
	if !changed {
		return nil
	}
	return &update
}

// applyWorkspaceSettings copies what the server returned into model. An unset
// description or context reads as empty, and a switch reads as Multica's
// default when its key is absent.
func applyWorkspaceSettings(model *workspaceSettingsModel, workspace *client.Workspace) {
	model.ID = types.StringValue(string(workspace.ID))
	model.Name = types.StringValue(workspace.Name)
	model.Description = types.StringValue(stringOrEmpty(workspace.Description))
	model.Context = types.StringValue(stringOrEmpty(workspace.Context))
	model.IssuePrefix = types.StringValue(workspace.IssuePrefix)
	for key, value := range model.settingFlags() {
		*value = types.BoolValue(workspace.Settings.Flag(key))
	}
	model.PRMergeStatus = types.StringValue(workspace.Settings.PRMergeStatus())
	model.AgentGitIdentityMode = types.StringValue(string(workspace.Settings.AgentGitIdentityMode()))
}
