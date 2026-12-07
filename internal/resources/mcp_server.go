package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// mcpServerNamePattern is the name rule the server enforces.
var mcpServerNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var (
	_ resource.ResourceWithConfigure      = &mcpServerResource{}
	_ resource.ResourceWithImportState    = &mcpServerResource{}
	_ resource.ResourceWithIdentity       = &mcpServerResource{}
	_ resource.ResourceWithValidateConfig = &mcpServerResource{}
)

// NewMCPServerResource returns the multica_mcp_server resource.
func NewMCPServerResource() resource.Resource {
	return &mcpServerResource{}
}

// NewMCPServerListResource returns the multica_mcp_server list resource, which finds the
// workspace's objects for `terraform query`.
func NewMCPServerListResource() list.ListResource {
	return newListResource(&mcpServerResource{}, listMCPServers)
}

// mcpServerResource manages one MCP server in the workspace library.
type mcpServerResource struct {
	client *client.Client
}

// mcpServerModel maps the multica_mcp_server schema.
type mcpServerModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Config          types.String `tfsdk:"config"`
	ConfigWO        types.String `tfsdk:"config_wo"`
	ConfigWOVersion types.Int64  `tfsdk:"config_wo_version"`
	Transport       types.String `tfsdk:"transport"`
}

func (r *mcpServerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mcp_server"
}

func (r *mcpServerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An MCP server in the workspace library. A library server does nothing until it is assigned to an agent " +
			"with `multica_agent_mcp_server`. Only workspace owners and admins may manage it.\n\n" +
			"Multica never returns `config`, so a change made to it outside Terraform is not detected, and an imported " +
			"server has no `config` in state until the next apply writes it. Destroying the server also removes every " +
			"assignment of it to an agent.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the server. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name, unique in the workspace: letters, digits, `-` and `_`. The agent's runtime mounts the server under it. " +
					"Renaming keeps the server's assignments.",
				Required: true,
			},
			"config": schema.StringAttribute{
				Description: "The server's entry, as a JSON object: what sits under its name in `mcpServers`, for example " +
					"`jsonencode({ url = \"https://example.com/mcp\" })`. Write-only on the server: a change made outside Terraform " +
					"is not detected, and import leaves it empty until the next apply. Set this or `config_wo`.",
				Optional:  true,
				Sensitive: true,
			},
			"config_wo": schema.StringAttribute{
				Description: "The same entry as `config`, but write-only: Terraform sends it and never stores it in state or plan. " +
					"Needs Terraform 1.11 or OpenTofu 1.11, and `config_wo_version`. Conflicts with `config`.",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
			},
			"config_wo_version": writeOnlyVersionAttribute("config_wo"),
			"transport": schema.StringAttribute{
				Description: "How Multica classifies `config`, for example `stdio` or `http`.",
				Computed:    true,
			},
		},
	}
}

func (r *mcpServerResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *mcpServerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *mcpServerResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config mcpServerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Name) && !mcpServerNamePattern.MatchString(config.Name.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("name"),
			"Invalid MCP server name",
			fmt.Sprintf("The name %q is empty or holds a character other than a letter, a digit, \"-\" or \"_\".", config.Name.ValueString()),
		)
	}

	validateWriteOnly(config.Config, config.ConfigWO, config.ConfigWOVersion, "config", &resp.Diagnostics)
	if config.Config.IsNull() && config.ConfigWO.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("config"),
			"Missing MCP server configuration",
			"Set config, or config_wo to keep the configuration out of state.",
		)
	}

	// The value is a secret, so the diagnostic does not quote it.
	entryPath, entryValue := path.Root("config"), config.Config
	if !config.ConfigWO.IsNull() {
		entryPath, entryValue = path.Root("config_wo"), config.ConfigWO
	}
	if isKnown(entryValue) {
		var entry map[string]json.RawMessage
		if err := json.Unmarshal([]byte(entryValue.ValueString()), &entry); err != nil || len(entry) == 0 {
			resp.Diagnostics.AddAttributeError(
				entryPath,
				"Invalid MCP server configuration",
				"The configuration is not a non-empty JSON object. Write it with jsonencode.",
			)
		}
	}
}

func (r *mcpServerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config mcpServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	server, err := r.client.MCPServers.Create(ctx, mcpServerRequest(plan, config))
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create MCP server",
			fmt.Sprintf("Creating MCP server %q in Multica failed: %s. Names must be unique in the workspace, and only owners and admins may add servers.", plan.Name.ValueString(), err),
		)
		return
	}

	applyMCPServer(&plan, server)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *mcpServerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state mcpServerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.MCPServerID(state.ID.ValueString())
	server, err := r.client.MCPServers.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read MCP server",
			fmt.Sprintf("Reading MCP server %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}

	// config is write-only, so state keeps what was last applied.
	applyMCPServer(&state, server)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *mcpServerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config mcpServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.MCPServerID(state.ID.ValueString())
	server, err := r.client.MCPServers.Update(ctx, id, mcpServerRequest(plan, config))
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update MCP server",
			fmt.Sprintf("Updating MCP server %q in Multica failed: %s.", id, err),
		)
		return
	}

	applyMCPServer(&plan, server)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *mcpServerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state mcpServerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.MCPServerID(state.ID.ValueString())
	err := r.client.MCPServers.Delete(ctx, id)
	// A server already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to delete MCP server",
			fmt.Sprintf("Deleting MCP server %q in Multica failed: %s.", id, err),
		)
	}
}

func (r *mcpServerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// mcpServerRequest is the create or update body for plan. Both send the
// whole server. A write-only config_wo is only in config, never in plan.
func mcpServerRequest(plan, config mcpServerModel) client.MCPServerRequest {
	entry := plan.Config
	if entry.IsNull() {
		entry = config.ConfigWO
	}
	return client.MCPServerRequest{
		Name:   plan.Name.ValueString(),
		Config: json.RawMessage(entry.ValueString()),
	}
}

// applyMCPServer copies what the server returned into model. config is never
// returned, so model keeps its own.
func applyMCPServer(model *mcpServerModel, server *client.MCPServer) {
	model.ID = types.StringValue(string(server.ID))
	model.Name = types.StringValue(server.Name)
	model.Transport = types.StringValue(server.Transport)
}

// listMCPServers is the lister of multica_mcp_server.
func listMCPServers(ctx context.Context, c *client.Client) ([]listedObject, error) {
	servers, err := c.MCPServers.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, len(servers))
	for i, server := range servers {
		objects[i] = idObject(string(server.ID), server.Name)
	}
	return objects, nil
}
