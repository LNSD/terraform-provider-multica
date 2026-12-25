package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &issueViewDataSource{}

// NewIssueViewDataSource returns the multica_issue_view data source.
func NewIssueViewDataSource() datasource.DataSource {
	return &issueViewDataSource{}
}

// issueViewDataSource looks up one saved issue view by name.
type issueViewDataSource struct {
	client *client.Client
}

// issueViewModel maps the multica_issue_view schema.
type issueViewModel struct {
	Name       types.String `tfsdk:"name"`
	ID         types.String `tfsdk:"id"`
	ScopeType  types.String `tfsdk:"scope_type"`
	ScopeID    types.String `tfsdk:"scope_id"`
	Visibility types.String `tfsdk:"visibility"`
}

func (d *issueViewDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_issue_view"
}

func (d *issueViewDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one saved issue view by name, among the workspace's shared views and the private views of the token's user. " +
			"Fails when no view or several views match.",
		Attributes: map[string]schema.Attribute{
			"name":       schema.StringAttribute{Description: "Name of the view. Compared exactly, case included.", Required: true},
			"id":         schema.StringAttribute{Description: "UUID of the view.", Computed: true},
			"scope_type": schema.StringAttribute{Description: "Which issues the view starts from: `workspace`, `project` or `my`.", Computed: true},
			"scope_id":   schema.StringAttribute{Description: "UUID of the project of a `project` view, null otherwise.", Computed: true},
			"visibility": schema.StringAttribute{Description: "Who sees the view: `workspace` or `private`.", Computed: true},
		},
	}
}

func (d *issueViewDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *issueViewDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config issueViewModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()

	items, err := d.client.IssueViews.List(ctx)
	if err != nil {
		listError("issue views", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.IssueView) bool { return item.Name == name }, lookup{Attribute: "name", Kind: "issue view", Plural: "issue views", Value: name}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := issueViewModel{
		Name:       stringOrNull(item.Name),
		ID:         stringOrNull(item.ID),
		ScopeType:  stringOrNull(item.ScopeType),
		ScopeID:    stringPointerOrNull(item.ScopeID),
		Visibility: stringOrNull(item.Visibility),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
