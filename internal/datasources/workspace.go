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
	IssuePrefix types.String `tfsdk:"issue_prefix"`
}

func (d *workspaceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workspace"
}

func (d *workspaceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the workspace the provider manages (the provider's `workspace` setting).",
		Attributes: map[string]schema.Attribute{
			"id":           schema.StringAttribute{Description: "UUID of the workspace.", Computed: true},
			"name":         schema.StringAttribute{Description: "Display name.", Computed: true},
			"slug":         schema.StringAttribute{Description: "URL name of the workspace.", Computed: true},
			"description":  schema.StringAttribute{Description: "Free-text summary. Empty when unset.", Computed: true},
			"issue_prefix": schema.StringAttribute{Description: "Prefix of every issue key, as `GAIA` in `GAIA-5`.", Computed: true},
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

	state := workspaceModel{
		ID:          types.StringValue(string(workspace.ID)),
		Name:        types.StringValue(workspace.Name),
		Slug:        types.StringValue(workspace.Slug),
		Description: types.StringValue(stringOrEmpty(workspace.Description)),
		IssuePrefix: types.StringValue(workspace.IssuePrefix),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// stringOrEmpty returns *value, or "" when value is nil.
func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
