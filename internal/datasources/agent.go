package datasources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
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

// agentModel maps the multica_agent data source schema.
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
		Description: "Looks up one active (not archived) agent in the workspace by name.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Description: "UUID of the agent.", Computed: true},
			"name":        schema.StringAttribute{Description: "Name of the agent, unique within the workspace.", Required: true},
			"description": schema.StringAttribute{Description: "Short free-text summary.", Computed: true},
			"avatar_url":  schema.StringAttribute{Description: "URL of the agent's picture, or an `emoji:` marker. Empty when the agent has no avatar. Sensitive because a URL to a private upload carries its download signature.", Computed: true, Sensitive: true},
			"runtime_id":  schema.StringAttribute{Description: "UUID of the runtime the agent runs on. Empty when the agent has no runtime.", Computed: true},
			"model":       schema.StringAttribute{Description: "Model ID the runtime uses. Empty means the runtime default.", Computed: true},
			"status":      schema.StringAttribute{Description: "Live state when the data source was read: `idle`, `working`, `blocked`, `error` or `offline`.", Computed: true},
			"owner_id":    schema.StringAttribute{Description: "UUID of the member who owns the agent.", Computed: true},
		},
	}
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
		resp.Diagnostics.AddError(
			"Unable to list agents",
			fmt.Sprintf("Listing agents from Multica failed: %s. Check that the token can access the workspace.", err),
		)
		return
	}

	// Agent names are unique within a workspace, so the first match is the
	// only one.
	for _, agent := range agents {
		if agent.Name != name {
			continue
		}
		ownerID := ""
		if agent.OwnerID != nil {
			ownerID = string(*agent.OwnerID)
		}
		avatarURL := ""
		if agent.AvatarURL != nil {
			avatarURL = *agent.AvatarURL
		}
		state := agentModel{
			ID:          types.StringValue(string(agent.ID)),
			Name:        types.StringValue(agent.Name),
			Description: types.StringValue(agent.Description),
			AvatarURL:   types.StringValue(avatarURL),
			RuntimeID:   types.StringValue(string(agent.RuntimeID)),
			Model:       types.StringValue(agent.Model),
			Status:      types.StringValue(string(agent.Status)),
			OwnerID:     types.StringValue(ownerID),
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
		return
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("name"),
		"Agent not found",
		fmt.Sprintf("No active agent named %q is in the configured workspace. Check the exact name of an active agent in Multica; archived agents are not listed.", name),
	)
}
