package datasources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var _ datasource.DataSourceWithConfigure = &runtimeDataSource{}

// NewRuntimeDataSource returns the multica_runtime data source.
func NewRuntimeDataSource() datasource.DataSource {
	return &runtimeDataSource{}
}

// runtimeDataSource looks up one runtime by name, so a configuration can
// bind an agent to it without hard-coding its UUID.
type runtimeDataSource struct {
	client *client.Client
}

// runtimeModel maps the multica_runtime schema, and each element of
// multica_runtimes.runtimes.
type runtimeModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	RuntimeProvider types.String `tfsdk:"runtime_provider"`
	RuntimeMode     types.String `tfsdk:"runtime_mode"`
	Status          types.String `tfsdk:"status"`
	OwnerID         types.String `tfsdk:"owner_id"`
	Visibility      types.String `tfsdk:"visibility"`
	DaemonID        types.String `tfsdk:"daemon_id"`
}

func (d *runtimeDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_runtime"
}

func (d *runtimeDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one runtime the token can see by name, and optionally `runtime_provider`. Fails when no runtime or several runtimes match.",
		Attributes:  runtimeAttributes(),
	}
	// The lookup keys are inputs here; every other attribute is computed.
	resp.Schema.Attributes["name"] = schema.StringAttribute{
		Description: "Name of the runtime as Multica shows it: the name a user set, otherwise the one its daemon reported. Compared exactly, case included.",
		Required:    true,
	}
	resp.Schema.Attributes["runtime_provider"] = schema.StringAttribute{
		Description: "Agent CLI behind the runtime, for example `claude` or `codex`. Set it to pick one of several runtimes with the same name. Compared exactly, case included.",
		Optional:    true,
		Computed:    true,
	}
}

func (d *runtimeDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (d *runtimeDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config runtimeModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	requireNonEmptyFilter(config.RuntimeProvider, "runtime_provider", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	name := config.Name.ValueString()
	provider := config.RuntimeProvider.ValueString()

	runtimes, err := d.client.Runtimes.List(ctx)
	if err != nil {
		listError("runtimes", err, &resp.Diagnostics)
		return
	}

	key := lookup{Attribute: "name", Kind: "runtime", Plural: "runtimes", Value: name}
	if provider != "" {
		key.Qualifier = fmt.Sprintf(" and runtime_provider %q", provider)
	}

	// The match takes two keys, name and runtime_provider, so it does not go
	// through findOne, which matches on one attribute.
	var matches []client.Runtime
	for _, runtime := range runtimes {
		if runtime.DisplayName() != name {
			continue
		}
		if provider != "" && runtime.Provider != provider {
			continue
		}
		matches = append(matches, runtime)
	}

	if len(matches) == 0 {
		noneFoundError(key, "Private runtimes are only visible to their owner and the members they are shared with.", &resp.Diagnostics)
		return
	}
	if len(matches) > 1 {
		fix := renameFix
		if provider == "" {
			fix = "Set runtime_provider, or rename one of them in Multica, so the lookup names exactly one."
		}
		severalFoundError(key, len(matches), fix, &resp.Diagnostics)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newRuntimeModel(matches[0]))...)
}
