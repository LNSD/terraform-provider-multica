package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

var (
	_ resource.ResourceWithConfigure       = &agentMCPServerResource{}
	_ resource.ResourceWithImportState     = &agentMCPServerResource{}
	_ resource.ResourceWithIdentity        = &agentMCPServerResource{}
	_ resource.ResourceWithUpgradeIdentity = &agentMCPServerResource{}
)

// NewAgentMCPServerResource returns the multica_agent_mcp_server resource.
func NewAgentMCPServerResource() resource.Resource {
	return &agentMCPServerResource{}
}

// NewAgentMCPServerListResource returns the multica_agent_mcp_server list resource, which finds the
// workspace's objects for `terraform query`.
func NewAgentMCPServerListResource() list.ListResource {
	return newListResource(&agentMCPServerResource{}, listAgentMCPServers)
}

// agentMCPServerResource manages the assignment of one library MCP server to
// one agent.
type agentMCPServerResource struct {
	client *client.Client
}

// agentMCPServerModel maps the multica_agent_mcp_server schema.
type agentMCPServerModel struct {
	AgentID  types.String `tfsdk:"agent_id"`
	ServerID types.String `tfsdk:"server_id"`
	Enabled  types.Bool   `tfsdk:"enabled"`
}

// agentMCPServerIdentity is the identity of an assignment: the agent and the
// MCP server it joins.
type agentMCPServerIdentity struct {
	AgentID  types.String `tfsdk:"agent_id"`
	ServerID types.String `tfsdk:"server_id"`
}

func (r *agentMCPServerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent_mcp_server"
}

func (r *agentMCPServerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Non-authoritative. Assigns an MCP server of the workspace library (`multica_mcp_server`) to an agent; other servers assigned to the agent are kept. " +
			"Only the agent's owner or a workspace owner or admin may manage it.\n\n" +
			"At run time Multica adds every enabled assigned server to the agent's own `mcp_config`, under the server's name. " +
			"When the agent's `mcp_config` has a server of the same name, the agent's own entry wins. " +
			"Creating the resource fails when the server is already assigned to the agent; import the assignment first. " +
			"Destroying the library server removes this assignment too; the next plan creates it again.",
		Attributes: map[string]schema.Attribute{
			"agent_id": schema.StringAttribute{
				Description: "UUID of the agent. Changing it replaces the assignment.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"server_id": schema.StringAttribute{
				Description: "UUID of the library server. Changing it replaces the assignment.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the agent gets the server on its runs. A disabled assignment stays in place. " +
					"Left unset, Terraform does not manage it, so a toggle made in Multica is kept; a new assignment then starts as the server sets it. `true` or `false` sets it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *agentMCPServerResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Version: 1,
		Attributes: map[string]identityschema.Attribute{
			"agent_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the agent.",
			},
			"server_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The UUID of the MCP server.",
			},
		},
	}
}

// agentMCPServerIdentityV0 is the identity v0.1.0 stored, version 0.
type agentMCPServerIdentityV0 struct {
	AgentID     types.String `tfsdk:"agent_id"`
	MCPServerID types.String `tfsdk:"mcp_server_id"`
}

// agentMCPServerIdentitySchemaV0 is the identity schema of v0.1.0. It never
// changes: it decodes identities stored by that release.
func agentMCPServerIdentitySchemaV0() *identityschema.Schema {
	return &identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"agent_id":      identityschema.StringAttribute{RequiredForImport: true},
			"mcp_server_id": identityschema.StringAttribute{RequiredForImport: true},
		},
	}
}

func (r *agentMCPServerResource) UpgradeIdentity(_ context.Context) map[int64]resource.IdentityUpgrader {
	return map[int64]resource.IdentityUpgrader{
		0: {PriorSchema: agentMCPServerIdentitySchemaV0(), IdentityUpgrader: upgradeAgentMCPServerIdentityV0},
	}
}

// upgradeAgentMCPServerIdentityV0 renames the mcp_server_id key of a v0.1.0
// identity to server_id, the name of the attribute.
func upgradeAgentMCPServerIdentityV0(ctx context.Context, req resource.UpgradeIdentityRequest, resp *resource.UpgradeIdentityResponse) {
	var v0 agentMCPServerIdentityV0
	resp.Diagnostics.Append(req.Identity.Get(ctx, &v0)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, agentMCPServerIdentity{AgentID: v0.AgentID, ServerID: v0.MCPServerID})...)
}

func (r *agentMCPServerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *agentMCPServerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan agentMCPServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var config agentMCPServerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Assigning a server already assigned succeeds and keeps the assignment
	// as it is, so Terraform would take over one made outside it, turn it
	// on, and remove it on destroy. Refuse rather than adopt it; importing
	// brings it into the plan instead.
	agentID, serverID := agentMCPServerIDs(plan)
	_, err := r.client.MCPServers.GetAssignmentEnabled(ctx, agentID, serverID)
	if err == nil {
		resp.Diagnostics.AddError(
			"MCP server already assigned",
			fmt.Sprintf("MCP server %q is already assigned to agent %q. "+
				"Import the assignment first, then apply to manage it:\n\n  terraform import multica_agent_mcp_server.<name> %s/%s", serverID, agentID, agentID, serverID),
		)
		return
	}
	if !client.IsNotFound(err) {
		resp.Diagnostics.AddError(
			"Unable to read MCP server assignment",
			fmt.Sprintf("Reading the MCP servers of agent %q from Multica failed: %s. Check that the token can access the agent.", agentID, err),
		)
		return
	}

	enabled, err := r.client.MCPServers.Assign(ctx, agentID, serverID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to assign MCP server",
			fmt.Sprintf("Assigning MCP server %q to agent %q in Multica failed: %s. The server must be in the agent's workspace.", serverID, agentID, err),
		)
		return
	}
	// Save the assignment before changing its toggle, so a failed toggle
	// leaves it in state rather than unmanaged on the agent.
	plan.Enabled = types.BoolValue(enabled)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, agentMCPServerIdentityOf(plan))...)
	// The toggle is not written when saving failed, when enabled is unset
	// (the server's value stays), or when it already matches.
	if resp.Diagnostics.HasError() || config.Enabled.IsNull() || enabled == config.Enabled.ValueBool() {
		return
	}
	if err := r.client.MCPServers.SetEnabled(ctx, agentID, serverID, config.Enabled.ValueBool()); err != nil {
		resp.Diagnostics.AddError(
			"Unable to set MCP server assignment",
			fmt.Sprintf("Setting MCP server %q of agent %q enabled failed: %s.", serverID, agentID, err),
		)
		return
	}

	plan.Enabled = config.Enabled
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, agentMCPServerIdentityOf(plan))...)
}

func (r *agentMCPServerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state agentMCPServerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	agentID, serverID := agentMCPServerIDs(state)
	enabled, err := r.client.MCPServers.GetAssignmentEnabled(ctx, agentID, serverID)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read MCP server assignment",
			fmt.Sprintf("Reading the MCP servers of agent %q from Multica failed: %s. Check that the token can access the agent.", agentID, err),
		)
		return
	}

	state.Enabled = types.BoolValue(enabled)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, agentMCPServerIdentityOf(state))...)
}

func (r *agentMCPServerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan agentMCPServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only enabled changes in place, and only when the configuration sets it.
	var config agentMCPServerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	agentID, serverID := agentMCPServerIDs(plan)
	if !config.Enabled.IsNull() {
		if err := r.client.MCPServers.SetEnabled(ctx, agentID, serverID, config.Enabled.ValueBool()); err != nil {
			resp.Diagnostics.AddError(
				"Unable to set MCP server assignment",
				fmt.Sprintf("Setting MCP server %q of agent %q enabled failed: %s.", serverID, agentID, err),
			)
			return
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, agentMCPServerIdentityOf(plan))...)
}

func (r *agentMCPServerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state agentMCPServerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	agentID, serverID := agentMCPServerIDs(state)
	err := r.client.MCPServers.Unassign(ctx, agentID, serverID)
	// An assignment already gone, with its server or agent, is what Delete
	// wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to unassign MCP server",
			fmt.Sprintf("Removing MCP server %q from agent %q in Multica failed: %s.", serverID, agentID, err),
		)
	}
}

// ImportState takes either the identity or the ID <agent_id>/<server_id>.
func (r *agentMCPServerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var identity agentMCPServerIdentity
	if req.ID != "" {
		agentID, serverID, ok := strings.Cut(req.ID, "/")
		if !ok || agentID == "" || serverID == "" {
			resp.Diagnostics.AddError(
				"Invalid import ID",
				fmt.Sprintf("The import ID %q is not <agent_id>/<server_id>.", req.ID),
			)
			return
		}
		identity = agentMCPServerIdentity{AgentID: types.StringValue(agentID), ServerID: types.StringValue(serverID)}
	} else {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("agent_id"), identity.AgentID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("server_id"), identity.ServerID)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
}

// agentMCPServerIDs returns the typed IDs of model.
func agentMCPServerIDs(model agentMCPServerModel) (client.AgentID, client.MCPServerID) {
	return client.AgentID(model.AgentID.ValueString()), client.MCPServerID(model.ServerID.ValueString())
}

// agentMCPServerIdentityOf returns the identity of the assignment model names.
func agentMCPServerIdentityOf(model agentMCPServerModel) agentMCPServerIdentity {
	return agentMCPServerIdentity{AgentID: model.AgentID, ServerID: model.ServerID}
}

// listAgentMCPServers is the lister of multica_agent_mcp_server.
func listAgentMCPServers(ctx context.Context, c *client.Client) ([]listedObject, error) {
	agents, err := c.Agents.List(ctx)
	if err != nil {
		return nil, err
	}
	var objects []listedObject
	for _, agent := range agents {
		if agent.ArchivedAt != nil {
			continue
		}
		serverIDs, err := c.MCPServers.ListAssigned(ctx, agent.ID)
		if err != nil {
			return nil, err
		}
		for _, serverID := range serverIDs {
			objects = append(objects, listedObject{
				identity:    agentMCPServerIdentity{AgentID: types.StringValue(string(agent.ID)), ServerID: types.StringValue(string(serverID))},
				displayName: agent.Name + " / " + string(serverID),
			})
		}
	}
	return objects, nil
}
