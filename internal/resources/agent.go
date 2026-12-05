// Package resources implements the Multica Terraform resources, one file per
// resource.
package resources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// Values of the visibility attribute.
const (
	// visibilityPrivate: only the agent's owner may invoke it.
	visibilityPrivate = "private"
	// visibilityWorkspace: every member of the workspace may invoke it.
	visibilityWorkspace = "workspace"
)

// uuidPattern is the form every Multica object ID is returned in. The server
// also accepts upper case, but returns lower case, so any other spelling
// would show a change on every plan.
var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

var (
	_ resource.ResourceWithConfigure      = &agentResource{}
	_ resource.ResourceWithImportState    = &agentResource{}
	_ resource.ResourceWithValidateConfig = &agentResource{}
)

// NewAgentResource returns the multica_agent resource.
func NewAgentResource() resource.Resource {
	return &agentResource{}
}

// agentResource manages one Multica agent.
type agentResource struct {
	client *client.Client
}

// agentModel maps the multica_agent schema.
type agentModel struct {
	ID                 types.String `tfsdk:"id"`
	Name               types.String `tfsdk:"name"`
	Description        types.String `tfsdk:"description"`
	Instructions       types.String `tfsdk:"instructions"`
	AvatarURL          types.String `tfsdk:"avatar_url"`
	RuntimeID          types.String `tfsdk:"runtime_id"`
	Model              types.String `tfsdk:"model"`
	ThinkingLevel      types.String `tfsdk:"thinking_level"`
	CustomArgs         types.List   `tfsdk:"custom_args"`
	CustomEnv          types.Map    `tfsdk:"custom_env"`
	McpConfig          types.String `tfsdk:"mcp_config"`
	Visibility         types.String `tfsdk:"visibility"`
	MaxConcurrentTasks types.Int64  `tfsdk:"max_concurrent_tasks"`
	SkillIDs           types.Set    `tfsdk:"skill_ids"`
}

func (r *agentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (r *agentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An AI agent in the Multica workspace. Destroying the resource archives the agent: Multica has no hard delete for agents.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "UUID of the agent. Also the import ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Display name, unique within the workspace.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Short free-text summary shown in the UI.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"avatar_url": schema.StringAttribute{
				Description: "URL of the agent's picture, for example the `url` of a `multica_file`. " +
					"Unset means the default avatar: Multica gives a new agent a random emoji, and removing a configured URL clears the avatar. " +
					"Sensitive because a URL to a private upload carries its download signature.",
				Optional:  true,
				Sensitive: true,
			},
			"instructions": schema.StringAttribute{
				Description: "The agent's system prompt.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"runtime_id": schema.StringAttribute{
				Description: "UUID of the runtime the agent runs on.",
				Required:    true,
			},
			"model": schema.StringAttribute{
				Description: "Model ID the runtime uses. Empty means the runtime default.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"thinking_level": schema.StringAttribute{
				Description: "Reasoning-effort setting. Empty means the runtime default. Valid values depend on the runtime.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"custom_args": schema.ListAttribute{
				Description: "Extra command-line arguments passed to the agent CLI.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{})),
			},
			"custom_env": schema.MapAttribute{
				Description: "Environment variables of the agent. This is the whole set: a variable missing here is removed from the agent. " +
					"Reading them is recorded in the workspace audit log.",
				ElementType: types.StringType,
				Optional:    true,
				Sensitive:   true,
			},
			"mcp_config": schema.StringAttribute{
				Description: "MCP server configuration, as a JSON document. Use `jsonencode` to write it.",
				Optional:    true,
				Sensitive:   true,
			},
			"visibility": schema.StringAttribute{
				Description: "Who may invoke the agent: `private` (only its owner) or `workspace` (every workspace member). Defaults to `private`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(visibilityPrivate),
			},
			"max_concurrent_tasks": schema.Int64Attribute{
				Description: "How many tasks the agent runs at once. The server picks a default when unset.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"skill_ids": schema.SetAttribute{
				Description: "UUIDs of the workspace skills bound to the agent. This is the whole set: a skill missing here is unbound from the agent.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
			},
		},
	}
}

func (r *agentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// ProviderData is nil until the provider itself is configured.
	if req.ProviderData == nil {
		return
	}
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *agentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config agentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnown(config.Visibility) {
		visibility := config.Visibility.ValueString()
		if visibility != visibilityPrivate && visibility != visibilityWorkspace {
			resp.Diagnostics.AddAttributeError(
				path.Root("visibility"),
				"Invalid visibility",
				fmt.Sprintf("The visibility %q is not supported. Use %q or %q.", visibility, visibilityPrivate, visibilityWorkspace),
			)
		}
	}

	if isKnown(config.SkillIDs) {
		for _, element := range config.SkillIDs.Elements() {
			skillID, ok := element.(types.String)
			if !ok || !isKnown(skillID) {
				continue
			}
			if !uuidPattern.MatchString(skillID.ValueString()) {
				resp.Diagnostics.AddAttributeError(
					path.Root("skill_ids"),
					"Invalid skill ID",
					fmt.Sprintf("The skill ID %q is not a lower-case UUID. Use the id of a multica_skill resource.", skillID.ValueString()),
				)
			}
		}
	}

	// Multica trims the URL and treats an empty one as unset, so either
	// would never match the state. The value is sensitive, so it is not quoted.
	if isKnown(config.AvatarURL) {
		avatarURL := config.AvatarURL.ValueString()
		if avatarURL == "" || hasSurroundingSpace(avatarURL) {
			resp.Diagnostics.AddAttributeError(
				path.Root("avatar_url"),
				"Invalid avatar URL",
				"The avatar_url is empty or starts or ends with whitespace, which Multica removes. Remove the attribute for the default avatar, or the whitespace.",
			)
		}
	}

	// The value is a secret, so the diagnostic does not quote it.
	if isKnown(config.McpConfig) && !json.Valid([]byte(config.McpConfig.ValueString())) {
		resp.Diagnostics.AddAttributeError(
			path.Root("mcp_config"),
			"Invalid MCP configuration",
			"The mcp_config attribute is not a valid JSON document. Write it with jsonencode.",
		)
	}
}

func (r *agentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var customArgs []string
	resp.Diagnostics.Append(plan.CustomArgs.ElementsAs(ctx, &customArgs, false)...)
	var customEnv map[string]string
	resp.Diagnostics.Append(plan.CustomEnv.ElementsAs(ctx, &customEnv, false)...)
	var skillIDs []client.SkillID
	resp.Diagnostics.Append(plan.SkillIDs.ElementsAs(ctx, &skillIDs, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	permission := permissionFor(plan.Visibility.ValueString())
	request := client.CreateAgentRequest{
		Name:          plan.Name.ValueString(),
		Description:   plan.Description.ValueString(),
		Instructions:  plan.Instructions.ValueString(),
		AvatarURL:     plan.AvatarURL.ValueStringPointer(),
		RuntimeID:     client.RuntimeID(plan.RuntimeID.ValueString()),
		Model:         plan.Model.ValueString(),
		ThinkingLevel: plan.ThinkingLevel.ValueString(),
		CustomArgs:    customArgs,
		CustomEnv:     customEnv,
		Permission:    &permission,
		SkillIDs:      skillIDs,
	}
	if !plan.McpConfig.IsNull() {
		request.McpConfig = json.RawMessage(plan.McpConfig.ValueString())
	}
	// Unknown means the user did not set it; the server then uses its default.
	if isKnown(plan.MaxConcurrentTasks) {
		request.MaxConcurrentTasks = int32(plan.MaxConcurrentTasks.ValueInt64())
	}

	agent, err := r.client.Agents.Create(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create agent",
			fmt.Sprintf("Creating agent %q in Multica failed: %s.", plan.Name.ValueString(), err),
		)
		return
	}

	// custom_env stays as planned: it was just sent in the create request.
	resp.Diagnostics.Append(applyAgent(ctx, &plan, agent)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *agentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state agentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.AgentID(state.ID.ValueString())
	agent, err := r.client.Agents.Get(ctx, id)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read agent",
			fmt.Sprintf("Reading agent %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
		)
		return
	}
	// Destroy archives the agent, so an archived agent is a deleted one.
	if agent.ArchivedAt != nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(applyAgent(ctx, &state, agent)...)

	// Reading the env is audited by the server, so it is skipped when there is
	// nothing to compare: no variables on the agent and none in the state.
	switch {
	case agent.HasCustomEnv:
		env, err := r.client.Agents.Env(ctx, id)
		if err != nil {
			resp.Diagnostics.AddError(
				"Unable to read agent environment",
				fmt.Sprintf("Reading the environment variables of agent %q failed: %s. Only the agent's owner or a workspace admin may read them.", id, err),
			)
			return
		}
		envValue, diags := types.MapValueFrom(ctx, types.StringType, env)
		resp.Diagnostics.Append(diags...)
		state.CustomEnv = envValue
	case !state.CustomEnv.IsNull():
		state.CustomEnv = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *agentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var customArgs []string
	resp.Diagnostics.Append(plan.CustomArgs.ElementsAs(ctx, &customArgs, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Every attribute is sent, so the request is the whole planned agent.
	name := plan.Name.ValueString()
	description := plan.Description.ValueString()
	instructions := plan.Instructions.ValueString()
	runtimeID := client.RuntimeID(plan.RuntimeID.ValueString())
	model := plan.Model.ValueString()
	thinkingLevel := plan.ThinkingLevel.ValueString()
	permission := permissionFor(plan.Visibility.ValueString())
	// A JSON null clears the MCP configuration.
	mcpConfig := json.RawMessage("null")
	if !plan.McpConfig.IsNull() {
		mcpConfig = json.RawMessage(plan.McpConfig.ValueString())
	}
	request := client.UpdateAgentRequest{
		Name:          &name,
		Description:   &description,
		Instructions:  &instructions,
		AvatarURL:     avatarUpdate(plan.AvatarURL, state.AvatarURL),
		RuntimeID:     &runtimeID,
		Model:         &model,
		ThinkingLevel: &thinkingLevel,
		CustomArgs:    &customArgs,
		McpConfig:     &mcpConfig,
		Permission:    &permission,
	}
	if isKnown(plan.MaxConcurrentTasks) {
		maxConcurrentTasks := int32(plan.MaxConcurrentTasks.ValueInt64())
		request.MaxConcurrentTasks = &maxConcurrentTasks
	}

	id := client.AgentID(state.ID.ValueString())

	// The skill bindings have their own endpoint, which replaces them all.
	// Their order around the update matters when the runtime changes: a
	// runtime without skill support (Qoder Cloud) refuses an agent that has
	// bindings, and refuses new bindings while the agent is on it. So an
	// empty set is applied before the update and any other set after it.
	skillsChanged := !plan.SkillIDs.Equal(state.SkillIDs)
	clearingSkills := skillsChanged && len(plan.SkillIDs.Elements()) == 0
	if clearingSkills {
		resp.Diagnostics.Append(r.setSkills(ctx, id, plan.SkillIDs)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	agent, err := r.client.Agents.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update agent",
			fmt.Sprintf("Updating agent %q in Multica failed: %s. Only the agent's owner or a workspace admin may update it.", id, err),
		)
		return
	}

	// The env has its own endpoint, which replaces every variable at once.
	if !plan.CustomEnv.Equal(state.CustomEnv) {
		var customEnv map[string]string
		resp.Diagnostics.Append(plan.CustomEnv.ElementsAs(ctx, &customEnv, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if err := r.client.Agents.SetEnv(ctx, id, customEnv); err != nil {
			resp.Diagnostics.AddError(
				"Unable to update agent environment",
				fmt.Sprintf("Setting the environment variables of agent %q failed: %s. Only the agent's owner or a workspace admin may set them.", id, err),
			)
			return
		}
	}

	plannedSkillIDs := plan.SkillIDs
	plan.ID = state.ID
	resp.Diagnostics.Append(applyAgent(ctx, &plan, agent)...)

	if skillsChanged && !clearingSkills {
		resp.Diagnostics.Append(r.setSkills(ctx, id, plannedSkillIDs)...)
		if resp.Diagnostics.HasError() {
			return
		}
		// The agent returned by the update predates the new bindings.
		plan.SkillIDs = plannedSkillIDs
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// setSkills replaces the agent's skill bindings with skillIDs.
func (r *agentResource) setSkills(ctx context.Context, id client.AgentID, skillIDs types.Set) diag.Diagnostics {
	var diags diag.Diagnostics
	var ids []client.SkillID
	diags.Append(skillIDs.ElementsAs(ctx, &ids, false)...)
	if diags.HasError() {
		return diags
	}
	if err := r.client.Agents.SetSkills(ctx, id, ids); err != nil {
		diags.AddError(
			"Unable to update agent skills",
			fmt.Sprintf("Setting the skills of agent %q failed: %s. Every skill must exist in the agent's workspace, and the agent's runtime must support skills.", id, err),
		)
	}
	return diags
}

func (r *agentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state agentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.AgentID(state.ID.ValueString())
	err := r.client.Agents.Archive(ctx, id)
	// An agent already gone is what Delete wants.
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to archive agent",
			fmt.Sprintf("Archiving agent %q in Multica failed: %s. Only the agent's owner or a workspace admin may archive it.", id, err),
		)
	}
}

func (r *agentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// applyAgent copies what the server returned into model. It leaves
// custom_env alone: the agent response does not carry it.
//
// A value the server hides from this caller (redacted custom_args or
// mcp_config) keeps what model already holds.
func applyAgent(ctx context.Context, model *agentModel, agent *client.Agent) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(string(agent.ID))
	model.Name = types.StringValue(agent.Name)
	model.Description = types.StringValue(agent.Description)
	model.Instructions = types.StringValue(agent.Instructions)
	model.AvatarURL = avatarURLValue(model.AvatarURL, agent.AvatarURL)
	model.RuntimeID = types.StringValue(string(agent.RuntimeID))
	model.Model = types.StringValue(agent.Model)
	model.ThinkingLevel = types.StringValue(agent.ThinkingLevel)
	model.Visibility = types.StringValue(visibilityOf(agent))
	model.MaxConcurrentTasks = types.Int64Value(int64(agent.MaxConcurrentTasks))

	skillIDs := []string{}
	for _, skill := range agent.Skills {
		skillIDs = append(skillIDs, string(skill.ID))
	}
	skillIDsValue, setDiags := types.SetValueFrom(ctx, types.StringType, skillIDs)
	diags.Append(setDiags...)
	model.SkillIDs = skillIDsValue

	if !agent.CustomArgsRedacted {
		// A nil slice would become a null list, and the attribute defaults to [].
		customArgs := []string{}
		customArgs = append(customArgs, agent.CustomArgs...)
		customArgsValue, listDiags := types.ListValueFrom(ctx, types.StringType, customArgs)
		diags.Append(listDiags...)
		model.CustomArgs = customArgsValue
	}

	if !agent.McpConfigRedacted {
		model.McpConfig = mcpConfigValue(model.McpConfig, agent.McpConfig)
	}

	return diags
}

// mcpConfigValue returns the mcp_config attribute for the JSON the server
// returned. The server stores the document as JSONB, which reorders keys and
// drops whitespace, so when the document means the same as the current value
// the current value is kept. Otherwise every apply would show a change.
func mcpConfigValue(current types.String, returned json.RawMessage) types.String {
	trimmed := bytes.TrimSpace(returned)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return types.StringNull()
	}
	if isKnown(current) && sameJSON([]byte(current.ValueString()), trimmed) {
		return current
	}
	return types.StringValue(string(trimmed))
}

// sameJSON reports whether two JSON documents hold the same value. A document
// that does not parse is never the same as anything.
func sameJSON(a, b []byte) bool {
	var aValue, bValue any
	if err := json.Unmarshal(a, &aValue); err != nil {
		return false
	}
	if err := json.Unmarshal(b, &bValue); err != nil {
		return false
	}
	return reflect.DeepEqual(aValue, bValue)
}

// permissionFor returns the invocation permission for a visibility value.
// ValidateConfig has already rejected anything but the two known values.
func permissionFor(visibility string) client.Permission {
	if visibility == visibilityWorkspace {
		return client.PublicPermission(client.WorkspaceTarget())
	}
	return client.PrivatePermission()
}

// visibilityOf maps the agent's permission back to a visibility value, the
// same way the server derives its legacy visibility field: an agent that
// the whole workspace may invoke is "workspace", any other is "private".
//
// An allow-list of single members or teams, set outside Terraform, therefore
// reads as "private".
func visibilityOf(agent *client.Agent) string {
	if agent.PermissionMode != client.PermissionModePublicTo {
		return visibilityPrivate
	}
	for _, target := range agent.InvocationTargets {
		if target.Type() == client.InvocationTargetWorkspace {
			return visibilityWorkspace
		}
	}
	return visibilityPrivate
}

// isKnown reports whether a value is set: neither null nor unknown.
func isKnown(value attr.Value) bool {
	return !value.IsNull() && !value.IsUnknown()
}

// avatarUpdate is the avatar_url to send on update. While the attribute
// stays unset it sends nothing, so the emoji Multica gave the agent at
// creation is kept. Removing a configured URL sends "", which clears it.
func avatarUpdate(plan, state types.String) *string {
	if plan.IsNull() && state.IsNull() {
		return nil
	}
	avatarURL := plan.ValueString()
	return &avatarURL
}

// avatarURLValue is the avatar_url to store, given the one the model holds
// (the plan, or the previous state) and the one the server returned.
func avatarURLValue(current types.String, server *string) types.String {
	// A cleared avatar comes back as "" or null; both mean unset.
	if server == nil || *server == "" {
		return types.StringNull()
	}
	// Multica gives every agent created without an avatar a random
	// "emoji:" one. While avatar_url is unset, that is the default.
	if current.IsNull() && strings.HasPrefix(*server, "emoji:") {
		return types.StringNull()
	}
	// An upload in private storage comes back as a signed URL for the same
	// stored object.
	if !current.IsNull() && client.IsServedAvatarURLFor(*server, current.ValueString()) {
		return current
	}
	return types.StringValue(*server)
}
