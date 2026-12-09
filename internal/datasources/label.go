package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// labelResourceTypes are what a label can be attached to.
var labelResourceTypes = []string{string(client.LabelResourceIssue), string(client.LabelResourceAgent), string(client.LabelResourceSkill)}

var _ datasource.DataSourceWithConfigure = &labelDataSource{}

// NewLabelDataSource returns the multica_label data source.
func NewLabelDataSource() datasource.DataSource {
	return &labelDataSource{}
}

// labelDataSource looks up one label by name among the labels of one resource
// type, where names are unique.
type labelDataSource struct {
	client *client.Client
}

// labelModel maps the multica_label schema.
type labelModel struct {
	Name         types.String `tfsdk:"name"`
	ResourceType types.String `tfsdk:"resource_type"`
	ID           types.String `tfsdk:"id"`
	Color        types.String `tfsdk:"color"`
}

func (d *labelDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_label"
}

func (d *labelDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one label in the workspace by name and resource type. Fails when no label matches, or when several do.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{Description: "Name of the label.", Required: true},
			"resource_type": schema.StringAttribute{Description: "What the label attaches to: `issue` (the default), `agent` or `skill`.", Optional: true, Computed: true,
				Validators: []validator.String{stringvalidator.OneOf(labelResourceTypes...)}},
			"id":    schema.StringAttribute{Description: "UUID of the label.", Computed: true},
			"color": schema.StringAttribute{Description: "Hex color, lower-case `#rrggbb`.", Computed: true},
		},
	}
}

func (d *labelDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *labelDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config labelModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()
	resourceType := client.LabelResourceIssue
	if !config.ResourceType.IsNull() {
		resourceType = client.LabelResourceType(config.ResourceType.ValueString())
	}
	items, err := d.client.Labels.List(ctx, resourceType)
	if err != nil {
		listError("labels", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.Label) bool { return item.Name == name }, lookup{Attribute: "name", Kind: "label", Plural: "labels", Value: name}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := labelModel{
		Name:         types.StringValue(item.Name),
		ResourceType: types.StringValue(string(resourceType)),
		ID:           types.StringValue(string(item.ID)),
		Color:        types.StringValue(item.Color),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
