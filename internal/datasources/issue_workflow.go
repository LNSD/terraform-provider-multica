package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &issueWorkflowDataSource{}

// NewIssueWorkflowDataSource returns the multica_issue_workflow data source.
func NewIssueWorkflowDataSource() datasource.DataSource {
	return &issueWorkflowDataSource{}
}

// issueWorkflowDataSource looks up one issue workflow by name.
type issueWorkflowDataSource struct {
	client *client.Client
}

// issueWorkflowModel maps the multica_issue_workflow schema.
type issueWorkflowModel struct {
	Name       types.String `tfsdk:"name"`
	ID         types.String `tfsdk:"id"`
	IsDefault  types.Bool   `tfsdk:"is_default"`
	StatusKeys types.List   `tfsdk:"status_keys"`
}

func (d *issueWorkflowDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_issue_workflow"
}

func (d *issueWorkflowDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one issue workflow in the workspace by name, the Default workflow included. Fails when no workflow or several workflows match. " +
			"A project uses the Default workflow with `workflow_id = \"\"`, not with its ID.",
		Attributes: map[string]schema.Attribute{
			"name":        schema.StringAttribute{Description: "Name of the workflow; the workspace's own is `Default`. Compared exactly, case included.", Required: true},
			"id":          schema.StringAttribute{Description: "UUID of the workflow.", Computed: true},
			"is_default":  schema.BoolAttribute{Description: "Whether this is the workspace's Default workflow, which projects without a workflow use.", Computed: true},
			"status_keys": schema.ListAttribute{Description: "Keys of the workflow's statuses, in board order.", ElementType: types.StringType, Computed: true},
		},
	}
}

func (d *issueWorkflowDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *issueWorkflowDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config issueWorkflowModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()

	items, err := d.client.IssueWorkflows.List(ctx)
	if err != nil {
		listError("issue workflows", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.IssueWorkflow) bool { return item.Name == name }, lookup{Attribute: "name", Kind: "issue workflow", Plural: "issue workflows", Value: name}, &resp.Diagnostics)
	if !ok {
		return
	}
	keys := make([]string, len(item.Steps))
	for i, step := range item.Steps {
		keys[i] = step.StatusKey
	}
	statusKeys, diags := types.ListValueFrom(ctx, types.StringType, keys)
	resp.Diagnostics.Append(diags...)
	state := issueWorkflowModel{
		Name:       stringOrNull(item.Name),
		ID:         stringOrNull(item.ID),
		IsDefault:  types.BoolValue(item.IsDefault),
		StatusKeys: statusKeys,
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
