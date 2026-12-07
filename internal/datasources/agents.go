package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &agentsDataSource{}

// NewAgentsDataSource returns the multica_agents data source.
func NewAgentsDataSource() datasource.DataSource {
	return &agentsDataSource{}
}

// agentsDataSource lists the workspace's active agents, optionally only
// those on one runtime.
type agentsDataSource struct {
	client *client.Client
}

// agentsModel maps the multica_agents schema.
type agentsModel struct {
	RuntimeID types.String `tfsdk:"runtime_id"`
	Agents    []agentModel `tfsdk:"agents"`
}

func (d *agentsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agents"
}

func (d *agentsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the active (not archived) agents in the workspace.",
		Attributes: map[string]schema.Attribute{
			"runtime_id": schema.StringAttribute{
				Description: "Only list agents that run on this runtime.",
				Optional:    true,
			},
			"agents": schema.ListNestedAttribute{
				Description: "The matching agents, in the order the server returns them.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: agentAttributes(),
				},
			},
		},
	}
}

func (d *agentsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *agentsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config agentsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	requireNonEmptyFilter(config.RuntimeID, "runtime_id", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	runtimeID := client.RuntimeID(config.RuntimeID.ValueString())

	agents, err := d.client.Agents.List(ctx)
	if err != nil {
		listError("agents", err, &resp.Diagnostics)
		return
	}

	// Empty, not nil: a nil slice would make the list null in state.
	config.Agents = []agentModel{}
	for _, agent := range agents {
		if runtimeID != "" && agent.RuntimeID != runtimeID {
			continue
		}
		config.Agents = append(config.Agents, newAgentModel(agent))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}
