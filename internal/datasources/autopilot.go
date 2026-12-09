package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &autopilotDataSource{}

// NewAutopilotDataSource returns the multica_autopilot data source.
func NewAutopilotDataSource() datasource.DataSource {
	return &autopilotDataSource{}
}

// autopilotDataSource looks up one autopilot by title.
type autopilotDataSource struct {
	client *client.Client
}

// autopilotModel maps the multica_autopilot schema.
type autopilotModel struct {
	Title      types.String `tfsdk:"title"`
	ID         types.String `tfsdk:"id"`
	Status     types.String `tfsdk:"status"`
	AssigneeID types.String `tfsdk:"assignee_id"`
}

func (d *autopilotDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_autopilot"
}

func (d *autopilotDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one autopilot in the workspace by title. Fails when no autopilot or several autopilots match.",
		Attributes: map[string]schema.Attribute{
			"title":       schema.StringAttribute{Description: "Title of the autopilot.", Required: true},
			"id":          schema.StringAttribute{Description: "UUID of the autopilot.", Computed: true},
			"status":      schema.StringAttribute{Description: "Whether the autopilot fires: `active` or `paused`.", Computed: true},
			"assignee_id": schema.StringAttribute{Description: "UUID of the agent or squad that does the work.", Computed: true},
		},
	}
}

func (d *autopilotDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *autopilotDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config autopilotModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	title := config.Title.ValueString()

	items, err := d.client.Autopilots.List(ctx)
	if err != nil {
		listError("autopilots", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.Autopilot) bool { return item.Title == title }, lookup{Attribute: "title", Kind: "autopilot", Plural: "autopilots", Value: title}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := autopilotModel{
		Title:      types.StringValue(item.Title),
		ID:         types.StringValue(string(item.ID)),
		Status:     types.StringValue(string(item.Status)),
		AssigneeID: types.StringValue(item.AssigneeID),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
