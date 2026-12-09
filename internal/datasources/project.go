package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &projectDataSource{}

// NewProjectDataSource returns the multica_project data source.
func NewProjectDataSource() datasource.DataSource {
	return &projectDataSource{}
}

// projectDataSource looks up one active project by title, for projects managed
// outside this configuration.
type projectDataSource struct {
	client *client.Client
}

// projectModel maps the multica_project schema.
type projectModel struct {
	Title       types.String `tfsdk:"title"`
	ID          types.String `tfsdk:"id"`
	Description types.String `tfsdk:"description"`
	Status      types.String `tfsdk:"status"`
	LeadID      types.String `tfsdk:"lead_id"`
	Visibility  types.String `tfsdk:"visibility"`
}

func (d *projectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (d *projectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one active (not archived) project the token can see by title. Fails when no project or several projects match.",
		Attributes: map[string]schema.Attribute{
			"title":       schema.StringAttribute{Description: "Title of the project.", Required: true},
			"id":          schema.StringAttribute{Description: "UUID of the project. Pass it where a project is expected, for example `multica_autopilot.project_id`.", Computed: true},
			"description": schema.StringAttribute{Description: "Free-text description. Empty when unset.", Computed: true},
			"status":      schema.StringAttribute{Description: "Where the project stands, for example `planned` or `in_progress`.", Computed: true},
			"lead_id":     schema.StringAttribute{Description: "UUID of the member or agent leading the project. Empty when it has no lead.", Computed: true},
			"visibility":  schema.StringAttribute{Description: "Who can see the project: `workspace` (every member) or `private` (its project members).", Computed: true},
		},
	}
}

func (d *projectDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *projectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config projectModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	title := config.Title.ValueString()

	items, err := d.client.Projects.List(ctx)
	if err != nil {
		listError("projects", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.Project) bool { return item.Title == title }, lookup{Attribute: "title", Kind: "project", Plural: "projects", Value: title}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := projectModel{
		Title:       types.StringValue(item.Title),
		ID:          types.StringValue(string(item.ID)),
		Description: types.StringValue(stringOrEmpty(item.Description)),
		Status:      types.StringValue(string(item.Status)),
		LeadID:      types.StringValue(stringOrEmpty(item.LeadID)),
		Visibility:  types.StringValue(string(item.Visibility)),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
