package datasources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &systemWakeupDataSource{}

// NewSystemWakeupDataSource returns the multica_system_wakeup data source.
func NewSystemWakeupDataSource() datasource.DataSource {
	return &systemWakeupDataSource{}
}

// systemWakeupDataSource reads the workspace default of one platform rule.
type systemWakeupDataSource struct {
	client *client.Client
}

// systemWakeupModel maps the multica_system_wakeup schema.
type systemWakeupModel struct {
	Rule               types.String `tfsdk:"rule"`
	Enabled            types.Bool   `tfsdk:"enabled"`
	Instruction        types.String `tfsdk:"instruction"`
	BuiltinInstruction types.String `tfsdk:"builtin_instruction"`
	Customized         types.Int64  `tfsdk:"customized"`
}

func (d *systemWakeupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_wakeup"
}

func (d *systemWakeupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the workspace default of a platform wakeup rule. Fails when no rule or several rules match.",
		Attributes: map[string]schema.Attribute{
			"rule":                schema.StringAttribute{Description: "Key of the rule, such as `child_done`. Compared exactly, case included.", Required: true},
			"enabled":             schema.BoolAttribute{Description: "Whether the rule wakes anyone.", Computed: true},
			"instruction":         schema.StringAttribute{Description: "The workspace's instruction; null when runs receive `builtin_instruction`.", Computed: true},
			"builtin_instruction": schema.StringAttribute{Description: "The platform's instruction.", Computed: true},
			"customized":          schema.Int64Attribute{Description: "Number of open issues whose rule a person changed by hand.", Computed: true},
		},
	}
}

func (d *systemWakeupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *systemWakeupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config systemWakeupModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rule := config.Rule.ValueString()

	items, err := d.client.SystemWakeups.List(ctx)
	if err != nil {
		listError("system wakeups", err, &resp.Diagnostics)
		return
	}

	item, ok := findOne(items, func(item client.SystemWakeup) bool { return item.Rule == rule }, lookup{Attribute: "rule", Kind: "system wakeup", Plural: "system wakeups", Value: rule}, &resp.Diagnostics)
	if !ok {
		return
	}
	state := newSystemWakeupModel(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func newSystemWakeupModel(item client.SystemWakeup) systemWakeupModel {
	return systemWakeupModel{
		Rule:               stringOrNull(item.Rule),
		Enabled:            types.BoolValue(item.Enabled),
		Instruction:        stringOrNull(item.Instruction),
		BuiltinInstruction: stringOrNull(item.BuiltinInstruction),
		Customized:         types.Int64Value(item.Customized),
	}
}
