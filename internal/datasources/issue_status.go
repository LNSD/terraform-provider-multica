package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &issueStatusDataSource{}

// NewIssueStatusDataSource returns the multica_issue_status data source.
func NewIssueStatusDataSource() datasource.DataSource {
	return &issueStatusDataSource{}
}

// issueStatusDataSource looks up one active issue status by name.
type issueStatusDataSource struct {
	client *client.Client
}

// issueStatusModel maps the multica_issue_status schema.
type issueStatusModel struct {
	Name     types.String `tfsdk:"name"`
	ID       types.String `tfsdk:"id"`
	Key      types.String `tfsdk:"key"`
	Category types.String `tfsdk:"category"`
}

func (d *issueStatusDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_issue_status"
}

func (d *issueStatusDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one active (not archived) issue status in the workspace by name, built-in or custom. Fails when no status or several statuses match.",
		Attributes: map[string]schema.Attribute{
			"name":     schema.StringAttribute{Description: "Name of the status, as Multica shows it.", Required: true},
			"id":       schema.StringAttribute{Description: "UUID of the status.", Computed: true},
			"key":      schema.StringAttribute{Description: "Key that issues and workflows store, for example `in_progress`.", Computed: true},
			"category": schema.StringAttribute{Description: "Lifecycle category: `unstarted`, `started`, `done` or `closed`.", Computed: true},
		},
	}
}

func (d *issueStatusDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *issueStatusDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config issueStatusModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()

	items, err := d.client.IssueStatuses.List(ctx)
	if err != nil {
		listError("issue statuses", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.IssueStatus) bool { return item.ArchivedAt == nil && item.Name == name }, lookup{Attribute: "name", Kind: "issue status", Plural: "issue statuses", Value: name}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := issueStatusModel{
		Name:     types.StringValue(item.Name),
		ID:       types.StringValue(string(item.ID)),
		Key:      types.StringValue(item.Key),
		Category: types.StringValue(string(item.LifecycleCategory())),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
