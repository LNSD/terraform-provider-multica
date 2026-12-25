package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &squadDataSource{}

// NewSquadDataSource returns the multica_squad data source.
func NewSquadDataSource() datasource.DataSource {
	return &squadDataSource{}
}

// squadDataSource looks up one active squad by name, for squads managed outside
// this configuration.
type squadDataSource struct {
	client *client.Client
}

// squadModel maps the multica_squad schema.
type squadModel struct {
	Name        types.String `tfsdk:"name"`
	ID          types.String `tfsdk:"id"`
	Description types.String `tfsdk:"description"`
	LeaderID    types.String `tfsdk:"leader_id"`
}

func (d *squadDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_squad"
}

func (d *squadDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one active (not archived) squad in the workspace by name. Fails when no squad or several squads match.",
		Attributes: map[string]schema.Attribute{
			"name":        schema.StringAttribute{Description: "Name of the squad. Compared exactly, case included.", Required: true},
			"id":          schema.StringAttribute{Description: "UUID of the squad.", Computed: true},
			"description": schema.StringAttribute{Description: "Free-text description. Null when unset.", Computed: true},
			"leader_id":   schema.StringAttribute{Description: "UUID of the agent that leads the squad.", Computed: true},
		},
	}
}

func (d *squadDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *squadDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config squadModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()

	items, err := d.client.Squads.List(ctx)
	if err != nil {
		listError("squads", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.Squad) bool { return item.Name == name }, lookup{Attribute: "name", Kind: "squad", Plural: "squads", Value: name}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := newSquadModel(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func newSquadModel(item client.Squad) squadModel {
	return squadModel{
		Name:        stringOrNull(item.Name),
		ID:          stringOrNull(item.ID),
		Description: stringOrNull(item.Description),
		LeaderID:    stringOrNull(item.LeaderID),
	}
}
