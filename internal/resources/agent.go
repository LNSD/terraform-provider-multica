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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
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
	_ resource.ResourceWithModifyPlan     = &agentResource{}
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
	PermissionMode     types.String `tfsdk:"permission_mode"`
	InvocationTargets  types.Set    `tfsdk:"invocation_targets"`
	MaxConcurrentTasks types.Int64  `tfsdk:"max_concurrent_tasks"`
	SkillIDs           types.Set    `tfsdk:"skill_ids"`
}

func (r *agentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (r *agentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An AI agent in the Multica workspace. Destroying the resource archives the agent, and Multica cancels the agent's pending and running tasks. Multica has no hard delete for agents.",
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
				Description: "Who may invoke the agent: `private` (only its owner) or `workspace` (every workspace member). " +
					"Deprecated: use `permission_mode` and `invocation_targets`, which can also name single members and teams. " +
					"Setting it replaces any allow-list on the server, and the plan shows that change. Conflicts with `permission_mode` and `invocation_targets`.",
				Optional:           true,
				Computed:           true,
				DeprecationMessage: "Use permission_mode and invocation_targets instead. visibility cannot express an allow-list of single members or teams.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"permission_mode": schema.StringAttribute{
				Description: "Who may invoke the agent: `private` (only its owner) or `public_to` (the members and teams in `invocation_targets`). " +
					"When neither this, `invocation_targets` nor `visibility` is set, the provider leaves the agent's permission as the server has it. " +
					"Only the agent's owner may change it; applying a change as anyone else fails.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"invocation_targets": schema.SetNestedAttribute{
				Description: "The allow-list of a `public_to` agent. Setting it without `permission_mode` implies `public_to`. Cannot be set with `permission_mode = \"private\"`.",
				Optional:    true,
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Description: "`workspace` (every workspace member), `member` (one member) or `team` (every member of one team).",
							Required:    true,
						},
						"id": schema.StringAttribute{
							Description: "For `member`, the member's user UUID (`user_id` of the `multica_member` data source); for `team`, the team UUID. Not set for `workspace`.",
							Optional:    true,
						},
					},
				},
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"max_concurrent_tasks": schema.Int64Attribute{
				Description: fmt.Sprintf("How many tasks the agent runs at once, from %d to %d. The server picks a default when unset.", client.MinMaxConcurrentTasks, client.MaxMaxConcurrentTasks),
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

	validatePermissionConfig(ctx, config, &resp.Diagnostics)

	// Checked before the requests convert the value to int32, which would
	// otherwise truncate a large one silently.
	if isKnown(config.MaxConcurrentTasks) {
		value := config.MaxConcurrentTasks.ValueInt64()
		if value < client.MinMaxConcurrentTasks || value > client.MaxMaxConcurrentTasks {
			resp.Diagnostics.AddAttributeError(
				path.Root("max_concurrent_tasks"),
				"Invalid max_concurrent_tasks",
				fmt.Sprintf("Multica accepts from %d to %d concurrent tasks per agent, but the configuration sets %d. Enter a value from %d to %d.",
					client.MinMaxConcurrentTasks, client.MaxMaxConcurrentTasks, value, client.MinMaxConcurrentTasks, client.MaxMaxConcurrentTasks),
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

	resp.Diagnostics.Append(validateAvatarURL(config.AvatarURL)...)

	// The value is a secret, so the diagnostic does not quote it.
	if isKnown(config.McpConfig) && !json.Valid([]byte(config.McpConfig.ValueString())) {
		resp.Diagnostics.AddAttributeError(
			path.Root("mcp_config"),
			"Invalid MCP configuration",
			"The mcp_config attribute is not a valid JSON document. Write it with jsonencode.",
		)
	}
}

func (r *agentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// A null plan is a destroy.
	if req.Plan.Raw.IsNull() {
		return
	}
	var config, plan agentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(planPermission(config, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func (r *agentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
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
		SkillIDs:      skillIDs,
	}
	// Without a configured permission the server's default applies.
	if configuresPermission(config) {
		permission, diags := plannedPermission(ctx, plan)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		request.Permission = &permission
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
	var plan, state, config agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var customArgs []string
	resp.Diagnostics.Append(plan.CustomArgs.ElementsAs(ctx, &customArgs, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Every attribute but the permission is sent, so the request is the
	// whole planned agent.
	name := plan.Name.ValueString()
	description := plan.Description.ValueString()
	instructions := plan.Instructions.ValueString()
	runtimeID := client.RuntimeID(plan.RuntimeID.ValueString())
	model := plan.Model.ValueString()
	thinkingLevel := plan.ThinkingLevel.ValueString()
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
	}
	// The permission is sent only when the configuration sets it, so an
	// allow-list set outside Terraform survives an unrelated update.
	if configuresPermission(config) {
		permission, diags := plannedPermission(ctx, plan)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		request.Permission = &permission
	}
	if isKnown(plan.MaxConcurrentTasks) {
		maxConcurrentTasks := int32(plan.MaxConcurrentTasks.ValueInt64())
		request.MaxConcurrentTasks = &maxConcurrentTasks
	}

	id := client.AgentID(state.ID.ValueString())

	// The update takes up to three writes. When one fails after another
	// succeeded, state is saved with what the server now holds, so the next
	// plan shows only what is left to do. written tracks that.
	written := state
	saveWritten := func() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
	}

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
		written.SkillIDs = plan.SkillIDs
	}

	agent, err := r.client.Agents.Update(ctx, id, request)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to update agent",
			fmt.Sprintf("Updating agent %q in Multica failed: %s. Only the agent's owner or a workspace admin may update it.", id, err),
		)
		saveWritten()
		return
	}

	// applyAgent keeps these planned values when the response means the
	// same or redacts them; every other attribute comes from the response.
	written.AvatarURL = plan.AvatarURL
	written.CustomArgs = plan.CustomArgs
	written.McpConfig = plan.McpConfig
	resp.Diagnostics.Append(applyAgent(ctx, &written, agent)...)
	if request.Permission != nil {
		checkPermissionApplied(plan, written, id, &resp.Diagnostics)
	}

	// The env has its own endpoint, which replaces every variable at once.
	if !plan.CustomEnv.Equal(state.CustomEnv) {
		// Each write is judged by its own diagnostics: a permission the
		// server ignored is already reported, and must not stop the rest.
		var customEnv map[string]string
		envDiags := plan.CustomEnv.ElementsAs(ctx, &customEnv, false)
		resp.Diagnostics.Append(envDiags...)
		if envDiags.HasError() {
			saveWritten()
			return
		}
		if err := r.client.Agents.SetEnv(ctx, id, customEnv); err != nil {
			resp.Diagnostics.AddError(
				"Unable to update agent environment",
				fmt.Sprintf("Setting the environment variables of agent %q failed: %s. Only the agent's owner or a workspace admin may set them.", id, err),
			)
			saveWritten()
			return
		}
		written.CustomEnv = plan.CustomEnv
	}

	if skillsChanged && !clearingSkills {
		skillDiags := r.setSkills(ctx, id, plan.SkillIDs)
		resp.Diagnostics.Append(skillDiags...)
		if skillDiags.HasError() {
			saveWritten()
			return
		}
		written.SkillIDs = plan.SkillIDs
	}

	saveWritten()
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
	model.PermissionMode = types.StringValue(string(agent.PermissionMode))
	invocationTargets, targetDiags := invocationTargetsValue(agent.InvocationTargets)
	diags.Append(targetDiags...)
	model.InvocationTargets = invocationTargets
	model.Visibility = visibilityFor(model.PermissionMode, model.InvocationTargets)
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

// isKnown reports whether a value is set: neither null nor unknown.
func isKnown(value attr.Value) bool {
	return !value.IsNull() && !value.IsUnknown()
}

// validateAvatarURL rejects an avatar_url Multica would change: it trims the
// URL and treats an empty one as unset, so either would never match the
// state. The value is sensitive, so it is not quoted.
func validateAvatarURL(value types.String) diag.Diagnostics {
	var diags diag.Diagnostics
	if !isKnown(value) {
		return diags
	}
	avatarURL := value.ValueString()
	if avatarURL == "" || hasSurroundingSpace(avatarURL) {
		diags.AddAttributeError(
			path.Root("avatar_url"),
			"Invalid avatar URL",
			"The avatar_url is empty or starts or ends with whitespace, which Multica removes. Remove the attribute for the default avatar, or the whitespace.",
		)
	}
	return diags
}

// avatarUpdate is the avatar_url to send on update. While the attribute
// stays unset it sends nothing, so the emoji Multica gave an agent at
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

// Who may invoke an agent is held in three attributes: permission_mode and
// invocation_targets, and the deprecated visibility, which can only say
// "owner only" or "the whole workspace". A configuration sets either
// visibility or the other two, never both.
//
// An agent whose configuration sets none of the three keeps whatever the
// server has: the provider then never sends a permission, so an allow-list
// set in the UI survives an unrelated update.

// Values of the permission_mode attribute.
const (
	permissionModePrivate  = string(client.PermissionModePrivate)
	permissionModePublicTo = string(client.PermissionModePublicTo)
)

// Values of the type attribute of an invocation target.
const (
	targetTypeWorkspace = string(client.InvocationTargetWorkspace)
	targetTypeMember    = string(client.InvocationTargetMember)
	targetTypeTeam      = string(client.InvocationTargetTeam)
)

// invocationTargetType is the object type of one invocation_targets element.
var invocationTargetType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"type": types.StringType,
	"id":   types.StringType,
}}

// invocationTargetModel maps one invocation_targets element.
type invocationTargetModel struct {
	Type types.String `tfsdk:"type"`
	// ID is null for a workspace target.
	ID types.String `tfsdk:"id"`
}

// configuresPermission reports whether the configuration says who may invoke
// the agent. Only then does the provider send a permission.
func configuresPermission(config agentModel) bool {
	return !config.Visibility.IsNull() || !config.PermissionMode.IsNull() || !config.InvocationTargets.IsNull()
}

// validatePermissionConfig rejects a permission the server would refuse or
// silently change.
func validatePermissionConfig(ctx context.Context, config agentModel, diags *diag.Diagnostics) {
	if isKnown(config.Visibility) {
		visibility := config.Visibility.ValueString()
		if visibility != visibilityPrivate && visibility != visibilityWorkspace {
			diags.AddAttributeError(
				path.Root("visibility"),
				"Invalid visibility",
				fmt.Sprintf("The visibility %q is not supported. Use %q or %q.", visibility, visibilityPrivate, visibilityWorkspace),
			)
		}
	}

	if !config.Visibility.IsNull() && (!config.PermissionMode.IsNull() || !config.InvocationTargets.IsNull()) {
		diags.AddAttributeError(
			path.Root("visibility"),
			"Conflicting permission attributes",
			"The visibility attribute cannot be set together with permission_mode or invocation_targets. Remove visibility: it is deprecated.",
		)
		return
	}

	if isKnown(config.PermissionMode) {
		mode := config.PermissionMode.ValueString()
		switch {
		case mode != permissionModePrivate && mode != permissionModePublicTo:
			diags.AddAttributeError(
				path.Root("permission_mode"),
				"Invalid permission mode",
				fmt.Sprintf("The permission_mode %q is not supported. Use %q or %q.", mode, permissionModePrivate, permissionModePublicTo),
			)
		case mode == permissionModePrivate && !config.InvocationTargets.IsNull():
			// The server ignores the targets of a private agent.
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Invocation targets on a private agent",
				"Only the owner may invoke a private agent, so invocation_targets cannot be set with permission_mode \"private\". Remove invocation_targets, or use permission_mode \"public_to\".",
			)
		case mode == permissionModePublicTo && config.InvocationTargets.IsNull():
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Missing invocation targets",
				"permission_mode \"public_to\" needs invocation_targets naming who may invoke the agent.",
			)
		}
	}

	if !isKnown(config.InvocationTargets) {
		return
	}
	if len(config.InvocationTargets.Elements()) == 0 {
		diags.AddAttributeError(
			path.Root("invocation_targets"),
			"Empty invocation targets",
			"invocation_targets needs at least one target. To let only the owner invoke the agent, use permission_mode \"private\" instead.",
		)
		return
	}
	var targets []invocationTargetModel
	diags.Append(config.InvocationTargets.ElementsAs(ctx, &targets, true)...)
	for _, target := range targets {
		validateInvocationTarget(target, diags)
	}
}

// validateInvocationTarget checks that a target's id matches its type.
func validateInvocationTarget(target invocationTargetModel, diags *diag.Diagnostics) {
	if !isKnown(target.Type) {
		return
	}
	targetType := target.Type.ValueString()
	switch targetType {
	case targetTypeWorkspace:
		if !target.ID.IsNull() {
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Invalid invocation target",
				"A \"workspace\" target covers every member and has no id. Remove the id.",
			)
		}
	case targetTypeMember, targetTypeTeam:
		if target.ID.IsNull() {
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Invalid invocation target",
				fmt.Sprintf("A %q target needs the id of the %s.", targetType, targetType),
			)
			return
		}
		if isKnown(target.ID) && !uuidPattern.MatchString(target.ID.ValueString()) {
			diags.AddAttributeError(
				path.Root("invocation_targets"),
				"Invalid invocation target",
				fmt.Sprintf("The %s id %q is not a lower-case UUID.", targetType, target.ID.ValueString()),
			)
		}
	default:
		diags.AddAttributeError(
			path.Root("invocation_targets"),
			"Invalid invocation target",
			fmt.Sprintf("The target type %q is not supported. Use %q, %q or %q.", targetType, targetTypeWorkspace, targetTypeMember, targetTypeTeam),
		)
	}
}

// planPermission fills in the permission attributes the configuration does
// not set but implies, so the plan shows what the apply will send.
//
// With visibility set, permission_mode and invocation_targets are planned
// from it. This is what makes a change visible when the server holds an
// allow-list that visibility cannot express: that allow-list reads back as
// visibility "private", so visibility alone would show no diff.
//
// With permission_mode or invocation_targets set, visibility is planned as
// the server will derive it.
//
// With none set, the prior state is kept by UseStateForUnknown.
func planPermission(config agentModel, plan *agentModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if !config.Visibility.IsNull() {
		if !isKnown(config.Visibility) {
			plan.PermissionMode = types.StringUnknown()
			plan.InvocationTargets = types.SetUnknown(invocationTargetType)
			return diags
		}
		plan.PermissionMode = types.StringValue(permissionModePrivate)
		targets := []client.InvocationTarget{}
		if config.Visibility.ValueString() == visibilityWorkspace {
			plan.PermissionMode = types.StringValue(permissionModePublicTo)
			targets = append(targets, client.WorkspaceTarget())
		}
		plan.InvocationTargets, diags = invocationTargetsValue(targets)
		return diags
	}

	if config.PermissionMode.IsNull() && config.InvocationTargets.IsNull() {
		return diags
	}

	// While the mode, or targets without a mode, are unknown, the
	// configuration may still resolve to any permission, or to none.
	if config.PermissionMode.IsUnknown() || (config.PermissionMode.IsNull() && config.InvocationTargets.IsUnknown()) {
		plan.PermissionMode = types.StringUnknown()
		// Configured targets stay as configured; only computed ones, which
		// could otherwise carry a stale set from the state, become unknown.
		if config.InvocationTargets.IsNull() {
			plan.InvocationTargets = types.SetUnknown(invocationTargetType)
		}
		plan.Visibility = types.StringUnknown()
		return diags
	}

	// Targets without a mode can only mean "public_to".
	if config.PermissionMode.IsNull() {
		plan.PermissionMode = types.StringValue(permissionModePublicTo)
	}
	if plan.PermissionMode.ValueString() == permissionModePrivate {
		plan.InvocationTargets, diags = invocationTargetsValue(nil)
	}
	plan.Visibility = visibilityFor(plan.PermissionMode, plan.InvocationTargets)

	// ValidateConfig sees only the configuration. ignore_changes can still
	// plan "public_to" with the prior, empty allow-list.
	if plan.PermissionMode.ValueString() == permissionModePublicTo && isKnown(plan.InvocationTargets) && len(plan.InvocationTargets.Elements()) == 0 {
		diags.AddAttributeError(
			path.Root("invocation_targets"),
			"Empty invocation targets",
			"The plan gives a \"public_to\" agent no invocation_targets, for example because ignore_changes keeps an empty allow-list. Set invocation_targets, or use permission_mode \"private\".",
		)
	}
	return diags
}

// visibilityFor derives the legacy visibility from permission_mode and
// invocation_targets, the way the server derives its visibility field: an
// agent the whole workspace may invoke is "workspace", any other is
// "private". Planning and reading both use it, so they always agree.
//
// An allow-list of single members or teams therefore reads as "private".
func visibilityFor(mode types.String, targets types.Set) types.String {
	if !isKnown(mode) || targets.IsUnknown() {
		return types.StringUnknown()
	}
	if mode.ValueString() != permissionModePublicTo {
		return types.StringValue(visibilityPrivate)
	}
	for _, element := range targets.Elements() {
		target, ok := element.(types.Object)
		if !ok {
			continue
		}
		targetType, ok := target.Attributes()["type"].(types.String)
		if !ok || targetType.IsUnknown() {
			return types.StringUnknown()
		}
		if targetType.ValueString() == targetTypeWorkspace {
			return types.StringValue(visibilityWorkspace)
		}
	}
	return types.StringValue(visibilityPrivate)
}

// plannedPermission builds the permission to send from the planned
// permission_mode and invocation_targets. Call it only when
// configuresPermission holds; planPermission has then made both known.
func plannedPermission(ctx context.Context, plan agentModel) (client.Permission, diag.Diagnostics) {
	if plan.PermissionMode.ValueString() == permissionModePrivate {
		return client.PrivatePermission(), nil
	}

	var models []invocationTargetModel
	diags := plan.InvocationTargets.ElementsAs(ctx, &models, false)
	if diags.HasError() {
		return client.Permission{}, diags
	}
	targets := []client.InvocationTarget{}
	for _, model := range models {
		id := model.ID.ValueString()
		switch model.Type.ValueString() {
		case targetTypeWorkspace:
			targets = append(targets, client.WorkspaceTarget())
		case targetTypeMember:
			targets = append(targets, client.MemberTarget(client.MemberID(id)))
		case targetTypeTeam:
			targets = append(targets, client.TeamTarget(client.TeamID(id)))
		}
	}
	// ValidateConfig and ModifyPlan reject an empty allow-list; this guard
	// keeps a missed case an error rather than a crash.
	if len(targets) == 0 {
		diags.AddAttributeError(
			path.Root("invocation_targets"),
			"Empty invocation targets",
			"A \"public_to\" agent needs at least one invocation target.",
		)
		return client.Permission{}, diags
	}
	return client.PublicPermission(targets[0], targets[1:]...), diags
}

// invocationTargetsValue is the invocation_targets attribute for the
// allow-list the server returned.
func invocationTargetsValue(targets []client.InvocationTarget) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics
	elements := []attr.Value{}
	for _, target := range targets {
		// The server stores a workspace target with the workspace's ID and
		// returns it, but the attribute has no id for a workspace target.
		id := types.StringNull()
		if target.ID() != "" && target.Type() != client.InvocationTargetWorkspace {
			id = types.StringValue(target.ID())
		}
		element, objectDiags := types.ObjectValue(invocationTargetType.AttrTypes, map[string]attr.Value{
			"type": types.StringValue(string(target.Type())),
			"id":   id,
		})
		diags.Append(objectDiags...)
		elements = append(elements, element)
	}
	if diags.HasError() {
		return types.SetUnknown(invocationTargetType), diags
	}
	value, setDiags := types.SetValue(invocationTargetType, elements)
	diags.Append(setDiags...)
	return value, diags
}

// checkPermissionApplied reports an error when the server did not store the
// permission the provider sent. Multica ignores a permission change from
// anyone but the agent's owner, without an error.
func checkPermissionApplied(plan, result agentModel, id client.AgentID, diags *diag.Diagnostics) {
	if plan.PermissionMode.Equal(result.PermissionMode) && plan.InvocationTargets.Equal(result.InvocationTargets) {
		return
	}
	diags.AddError(
		"Agent permission not changed",
		fmt.Sprintf("Multica did not change who may invoke agent %q. Only the agent's owner may change who can invoke it, and the server ignores the change from anyone else. "+
			"Apply as the owner, or remove permission_mode, invocation_targets and visibility from the configuration to leave the permission as it is.", id),
	)
}
