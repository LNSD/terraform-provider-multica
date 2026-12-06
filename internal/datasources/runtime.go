package datasources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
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

func newRuntimeModel(runtime client.Runtime) runtimeModel {
	ownerID := ""
	if runtime.OwnerID != nil {
		ownerID = string(*runtime.OwnerID)
	}
	daemonID := types.StringNull()
	if runtime.DaemonID != nil {
		daemonID = types.StringValue(string(*runtime.DaemonID))
	}
	return runtimeModel{
		ID:              types.StringValue(string(runtime.ID)),
		Name:            types.StringValue(runtime.DisplayName()),
		RuntimeProvider: types.StringValue(runtime.Provider),
		RuntimeMode:     types.StringValue(runtime.RuntimeMode),
		Status:          types.StringValue(runtime.Status),
		OwnerID:         types.StringValue(ownerID),
		Visibility:      types.StringValue(runtime.Visibility),
		DaemonID:        daemonID,
	}
}

func (d *runtimeDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_runtime"
}

func (d *runtimeDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one runtime in the workspace by name, and optionally runtime_provider. Fails unless exactly one visible runtime matches.",
		Attributes:  runtimeAttributes(),
	}
	// The lookup keys are inputs here; every other attribute is computed.
	resp.Schema.Attributes["name"] = schema.StringAttribute{
		Description: "Name of the runtime as Multica shows it: the name a user set, otherwise the one its daemon reported.",
		Required:    true,
	}
	resp.Schema.Attributes["runtime_provider"] = schema.StringAttribute{
		Description: "Agent CLI behind the runtime, for example `claude` or `codex`. Set it to pick one of several runtimes with the same name.",
		Optional:    true,
		Computed:    true,
	}
}

// runtimeAttributes is the schema of runtimeModel with every attribute
// computed: the elements of multica_runtimes.runtimes, and the base of
// multica_runtime.
func runtimeAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":               schema.StringAttribute{Description: "UUID of the runtime. Pass it to `multica_agent.runtime_id`.", Computed: true},
		"name":             schema.StringAttribute{Description: "Name of the runtime as Multica shows it.", Computed: true},
		"runtime_provider": schema.StringAttribute{Description: "Agent CLI behind the runtime, for example `claude` or `codex`.", Computed: true},
		"runtime_mode":     schema.StringAttribute{Description: "`local` or `cloud`.", Computed: true},
		"status":           schema.StringAttribute{Description: "`online` or `offline`, when the data source was read.", Computed: true},
		"owner_id":         schema.StringAttribute{Description: "UUID of the member who owns the runtime.", Computed: true},
		"visibility":       schema.StringAttribute{Description: "`private` (owner and members it is shared with) or `public` (every workspace member).", Computed: true},
		"daemon_id":        schema.StringAttribute{Description: "ID of the machine whose daemon registered the runtime. Pass it to `multica_runtime_profile.daemon_id`. Null for a cloud runtime.", Computed: true},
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
		resp.Diagnostics.AddError(
			"Unable to list runtimes",
			fmt.Sprintf("Listing runtimes from Multica failed: %s. Check that the token can access the workspace.", err),
		)
		return
	}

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
		resp.Diagnostics.AddAttributeError(
			path.Root("name"),
			"Runtime not found",
			fmt.Sprintf("No runtime named %q%s is visible to the token. Check the name in the Multica runtimes page; private runtimes are only visible to their owner and the members they are shared with.", name, providerSuffix(provider)),
		)
		return
	}
	if len(matches) > 1 {
		resp.Diagnostics.AddError(
			"Several runtimes match",
			fmt.Sprintf("%d runtimes are named %q%s. Set runtime_provider, or give the runtimes distinct names in Multica.", len(matches), name, providerSuffix(provider)),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newRuntimeModel(matches[0]))...)
}

// providerSuffix describes the provider filter in a diagnostic, or returns
// "" when there is none.
func providerSuffix(provider string) string {
	if provider == "" {
		return ""
	}
	return fmt.Sprintf(" with provider %q", provider)
}
