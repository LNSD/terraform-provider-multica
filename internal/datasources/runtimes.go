package datasources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &runtimesDataSource{}

// NewRuntimesDataSource returns the multica_runtimes data source.
func NewRuntimesDataSource() datasource.DataSource {
	return &runtimesDataSource{}
}

// runtimesDataSource lists the workspace's runtimes, optionally only those of
// one provider.
type runtimesDataSource struct {
	client *client.Client
}

// runtimesModel maps the multica_runtimes schema.
type runtimesModel struct {
	RuntimeProvider types.String   `tfsdk:"runtime_provider"`
	Runtimes        []runtimeModel `tfsdk:"runtimes"`
}

func (d *runtimesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_runtimes"
}

func (d *runtimesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the runtimes in the workspace that the token can see.",
		Attributes: map[string]schema.Attribute{
			"runtime_provider": schema.StringAttribute{
				Description: "Only list runtimes of this agent CLI, for example `claude` or `codex`.",
				Optional:    true,
			},
			"runtimes": schema.ListNestedAttribute{
				Description: "The matching runtimes, in the order the server returns them.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: runtimeAttributes(),
				},
			},
		},
	}
}

func (d *runtimesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *runtimesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config runtimesModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	requireNonEmptyFilter(config.RuntimeProvider, "runtime_provider", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	provider := config.RuntimeProvider.ValueString()

	runtimes, err := d.client.Runtimes.List(ctx)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to list runtimes",
			fmt.Sprintf("Listing runtimes from Multica failed: %s. Check that the token can access the workspace.", err),
		)
		return
	}

	// Empty, not nil: a nil slice would make the list null in state.
	config.Runtimes = []runtimeModel{}
	for _, runtime := range runtimes {
		if provider != "" && runtime.Provider != provider {
			continue
		}
		config.Runtimes = append(config.Runtimes, newRuntimeModel(runtime))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}
