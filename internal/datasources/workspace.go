package datasources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &workspaceDataSource{}

// NewWorkspaceDataSource returns the multica_workspace data source.
func NewWorkspaceDataSource() datasource.DataSource {
	return &workspaceDataSource{}
}

// workspaceDataSource reads the workspace the provider is configured for.
type workspaceDataSource struct {
	client *client.Client
}

// workspaceModel maps the multica_workspace schema.
type workspaceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Slug        types.String `tfsdk:"slug"`
	Description types.String `tfsdk:"description"`
	Context     types.String `tfsdk:"context"`
	IssuePrefix types.String `tfsdk:"issue_prefix"`

	GitHubEnabled            types.Bool   `tfsdk:"github_enabled"`
	GitHubPRSidebarEnabled   types.Bool   `tfsdk:"github_pr_sidebar_enabled"`
	GitHubAutoLinkPRsEnabled types.Bool   `tfsdk:"github_auto_link_prs_enabled"`
	CoAuthoredByEnabled      types.Bool   `tfsdk:"co_authored_by_enabled"`
	PRMergeStatus            types.String `tfsdk:"pr_merge_status"`
	AgentGitIdentityMode     types.String `tfsdk:"agent_git_identity_mode"`
}

func (d *workspaceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workspace"
}

func (d *workspaceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the workspace the provider manages (the provider's `workspace` setting).",
		Attributes: map[string]schema.Attribute{
			"id":                           schema.StringAttribute{Description: "UUID of the workspace.", Computed: true},
			"name":                         schema.StringAttribute{Description: "Display name.", Computed: true},
			"slug":                         schema.StringAttribute{Description: "URL name of the workspace.", Computed: true},
			"description":                  schema.StringAttribute{Description: "Free-text summary. Null when unset.", Computed: true},
			"context":                      schema.StringAttribute{Description: "Text every agent in the workspace receives with its instructions. Null when unset.", Computed: true},
			"issue_prefix":                 schema.StringAttribute{Description: "Prefix of every issue key, as `GAIA` in `GAIA-5`.", Computed: true},
			"github_enabled":               schema.BoolAttribute{Description: "GitHub master switch. When `false`, the other GitHub switches have no effect, but they keep the values shown here.", Computed: true},
			"github_pr_sidebar_enabled":    schema.BoolAttribute{Description: "Whether issues show their linked pull requests.", Computed: true},
			"github_auto_link_prs_enabled": schema.BoolAttribute{Description: "Whether a pull request is linked to the issues it names.", Computed: true},
			"co_authored_by_enabled":       schema.BoolAttribute{Description: "Whether agents' commits get a `Co-authored-by` trailer.", Computed: true},
			"pr_merge_status":              schema.StringAttribute{Description: "Key of the status an issue moves to when every linked pull request is merged, or `none`.", Computed: true},
			"agent_git_identity_mode":      schema.StringAttribute{Description: "Who agents' Git work is attributed to: `bot` (the agent, through the Multica GitHub App, with an attribution line in every pull request body) or `host` (the daemon host's Git identity). `host` when unset.", Computed: true},
		},
	}
}

func (d *workspaceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *workspaceDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	id := d.client.WorkspaceID()
	workspace, err := d.client.Workspaces.Get(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read workspace",
			fmt.Sprintf("Reading workspace %q from Multica failed: %s. Check the provider's workspace setting and that the token's member belongs to it.", id, err),
		)
		return
	}

	state := newWorkspaceModel(workspace)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func newWorkspaceModel(workspace *client.Workspace) workspaceModel {
	return workspaceModel{
		ID:          stringOrNull(workspace.ID),
		Name:        stringOrNull(workspace.Name),
		Slug:        stringOrNull(workspace.Slug),
		Description: stringPointerOrNull(workspace.Description),
		Context:     stringPointerOrNull(workspace.Context),
		IssuePrefix: stringOrNull(workspace.IssuePrefix),

		GitHubEnabled:            types.BoolValue(workspace.Settings.Flag(client.SettingGitHubEnabled)),
		GitHubPRSidebarEnabled:   types.BoolValue(workspace.Settings.Flag(client.SettingGitHubPRSidebarEnabled)),
		GitHubAutoLinkPRsEnabled: types.BoolValue(workspace.Settings.Flag(client.SettingGitHubAutoLinkPRsEnabled)),
		CoAuthoredByEnabled:      types.BoolValue(workspace.Settings.Flag(client.SettingCoAuthoredByEnabled)),
		PRMergeStatus:            stringOrNull(workspace.Settings.PRMergeStatus()),
		AgentGitIdentityMode:     stringOrNull(workspace.Settings.AgentGitIdentityMode()),
	}
}
