package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &mcpServerDataSource{}

// NewMCPServerDataSource returns the multica_mcp_server data source.
func NewMCPServerDataSource() datasource.DataSource {
	return &mcpServerDataSource{}
}

// mcpServerDataSource looks up one MCP server of the workspace library by name.
type mcpServerDataSource struct {
	client *client.Client
}

// mcpServerModel maps the multica_mcp_server schema.
type mcpServerModel struct {
	Name      types.String `tfsdk:"name"`
	ID        types.String `tfsdk:"id"`
	Transport types.String `tfsdk:"transport"`
}

func (d *mcpServerDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mcp_server"
}

func (d *mcpServerDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one MCP server in the workspace library by name. Fails when no server or several servers match.",
		Attributes: map[string]schema.Attribute{
			"name":      schema.StringAttribute{Description: "Name of the MCP server in the workspace library. Compared exactly, case included.", Required: true},
			"id":        schema.StringAttribute{Description: "UUID of the MCP server. Pass it to `multica_agent_mcp_server.server_id`.", Computed: true},
			"transport": schema.StringAttribute{Description: "How the server is reached, for example `stdio` or `http`.", Computed: true},
		},
	}
}

func (d *mcpServerDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *mcpServerDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config mcpServerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()

	items, err := d.client.MCPServers.List(ctx)
	if err != nil {
		listError("MCP servers", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.MCPServer) bool { return item.Name == name }, lookup{Attribute: "name", Kind: "MCP server", Plural: "MCP servers", Value: name}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := mcpServerModel{
		Name:      stringOrNull(item.Name),
		ID:        stringOrNull(item.ID),
		Transport: stringOrNull(item.Transport),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
