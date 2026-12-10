package datasources

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &propertyDataSource{}

// NewPropertyDataSource returns the multica_property data source.
func NewPropertyDataSource() datasource.DataSource {
	return &propertyDataSource{}
}

// propertyDataSource looks up one active custom issue property by name.
type propertyDataSource struct {
	client *client.Client
}

// propertyModel maps the multica_property schema.
type propertyModel struct {
	Name        types.String `tfsdk:"name"`
	ID          types.String `tfsdk:"id"`
	Type        types.String `tfsdk:"type"`
	Description types.String `tfsdk:"description"`
}

func (d *propertyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_property"
}

func (d *propertyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one active (not archived) custom issue property in the workspace by name. Fails when no property matches, or when several do.",
		Attributes: map[string]schema.Attribute{
			"name":        schema.StringAttribute{Description: "Name of the property. Compared case-insensitively, as the server does.", Required: true},
			"id":          schema.StringAttribute{Description: "UUID of the property.", Computed: true},
			"type":        schema.StringAttribute{Description: "Value type, for example `text` or `select`.", Computed: true},
			"description": schema.StringAttribute{Description: "Short free-text summary. Null when unset.", Computed: true},
		},
	}
}

func (d *propertyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *propertyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config propertyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()

	items, err := d.client.Properties.List(ctx)
	if err != nil {
		listError("properties", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.Property) bool { return strings.EqualFold(item.Name, name) }, lookup{Attribute: "name", Kind: "property", Plural: "properties", Value: name}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := newPropertyModel(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func newPropertyModel(item client.Property) propertyModel {
	return propertyModel{
		Name:        stringOrNull(item.Name),
		ID:          stringOrNull(item.ID),
		Type:        stringOrNull(item.Type),
		Description: stringOrNull(item.Description),
	}
}
