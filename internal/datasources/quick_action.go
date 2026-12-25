package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &quickActionDataSource{}

// NewQuickActionDataSource returns the multica_quick_action data source.
func NewQuickActionDataSource() datasource.DataSource {
	return &quickActionDataSource{}
}

// quickActionDataSource looks up one issue quick action by name.
type quickActionDataSource struct {
	client *client.Client
}

// quickActionModel maps the multica_quick_action schema.
type quickActionModel struct {
	Name         types.String `tfsdk:"name"`
	ID           types.String `tfsdk:"id"`
	AssigneeType types.String `tfsdk:"assignee_type"`
	AssigneeID   types.String `tfsdk:"assignee_id"`
	Visibility   types.String `tfsdk:"visibility"`
	Status       types.String `tfsdk:"status"`
}

func (d *quickActionDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_quick_action"
}

func (d *quickActionDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one issue quick action by name, among the workspace's public actions and the private actions of the token's user, archived ones included. " +
			"Fails when no action or several actions match.",
		Attributes: map[string]schema.Attribute{
			"name":          schema.StringAttribute{Description: "Name of the action. Compared exactly, case included.", Required: true},
			"id":            schema.StringAttribute{Description: "UUID of the action.", Computed: true},
			"assignee_type": schema.StringAttribute{Description: "What `assignee_id` names: `agent` or `squad`. Null for an action with no assignee.", Computed: true},
			"assignee_id":   schema.StringAttribute{Description: "UUID of the agent or squad the action calls, or null for none.", Computed: true},
			"visibility":    schema.StringAttribute{Description: "Who sees the action: `public` or `private`.", Computed: true},
			"status":        schema.StringAttribute{Description: "Whether the action is offered on issues: `active` or `archived`.", Computed: true},
		},
	}
}

func (d *quickActionDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *quickActionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config quickActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()

	items, err := d.client.QuickActions.List(ctx)
	if err != nil {
		listError("quick actions", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.QuickAction) bool { return item.Name == name }, lookup{Attribute: "name", Kind: "quick action", Plural: "quick actions", Value: name}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := newQuickActionModel(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func newQuickActionModel(item client.QuickAction) quickActionModel {
	return quickActionModel{
		Name:         stringOrNull(item.Name),
		ID:           stringOrNull(item.ID),
		AssigneeType: stringOrNull(item.AssigneeType),
		AssigneeID:   stringOrNull(item.AssigneeID),
		Visibility:   stringOrNull(item.Visibility),
		Status:       stringOrNull(item.Status),
	}
}
