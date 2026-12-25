package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &agentDataSource{}

// NewAgentDataSource returns the multica_agent data source.
func NewAgentDataSource() datasource.DataSource {
	return &agentDataSource{}
}

// agentDataSource looks up one active agent by name, for agents managed
// outside this configuration.
type agentDataSource struct {
	client *client.Client
}

// agentModel maps the multica_agent data source schema, and each element
// of multica_agents.agents.
type agentModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	AvatarURL   types.String `tfsdk:"avatar_url"`
	RuntimeID   types.String `tfsdk:"runtime_id"`
	Model       types.String `tfsdk:"model"`
	Status      types.String `tfsdk:"status"`
	OwnerID     types.String `tfsdk:"owner_id"`
}

func (d *agentDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (d *agentDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one active (not archived) agent in the workspace by name. Fails when no agent or several agents match.",
		Attributes:  agentAttributes(),
	}
	// The lookup key is an input here; every other attribute is computed.
	resp.Schema.Attributes["name"] = schema.StringAttribute{Description: "Name of the agent, unique within the workspace. Compared exactly, case included.", Required: true}
}

func (d *agentDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *agentDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config agentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()

	agents, err := d.client.Agents.List(ctx)
	if err != nil {
		listError("agents", err, &resp.Diagnostics)
		return
	}

	key := lookup{Attribute: "name", Kind: "agent", Plural: "agents", Value: name}

	// The loop stays instead of findOne because the not-found detail names the
	// archived-agent case, which findOne cannot carry.
	var matches []client.Agent
	for _, agent := range agents {
		if agent.Name == name {
			matches = append(matches, agent)
		}
	}

	if len(matches) == 0 {
		noneFoundError(key, "Archived agents are not listed.", &resp.Diagnostics)
		return
	}
	if len(matches) > 1 {
		severalFoundError(key, len(matches), renameFix, &resp.Diagnostics)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newAgentModel(matches[0]))...)
}
