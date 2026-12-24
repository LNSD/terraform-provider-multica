package resources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// uuidPattern is the form every Multica object ID is returned in. The server
// also accepts upper case, but returns lower case, so any other spelling
// would show a change on every plan.
var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

var (
	_ resource.ResourceWithConfigure      = &agentResource{}
	_ resource.ResourceWithImportState    = &agentResource{}
	_ resource.ResourceWithIdentity       = &agentResource{}
	_ resource.ResourceWithValidateConfig = &agentResource{}
	_ resource.ResourceWithModifyPlan     = &agentResource{}
)

// NewAgentResource returns the multica_agent resource.
func NewAgentResource() resource.Resource {
	return &agentResource{}
}

// NewAgentListResource returns the multica_agent list resource, which finds the
// workspace's objects for `terraform query`.
func NewAgentListResource() list.ListResource {
	return newListResource(&agentResource{}, listAgents)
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
	CustomEnvWO        types.Map    `tfsdk:"custom_env_wo"`
	CustomEnvWOVersion types.Int64  `tfsdk:"custom_env_wo_version"`
	McpConfig          types.String `tfsdk:"mcp_config"`
	McpConfigWO        types.String `tfsdk:"mcp_config_wo"`
	McpConfigWOVersion types.Int64  `tfsdk:"mcp_config_wo_version"`
	Visibility         types.String `tfsdk:"visibility"`
	PermissionMode     types.String `tfsdk:"permission_mode"`
	InvocationTargets  types.Set    `tfsdk:"invocation_targets"`
	MaxConcurrentTasks types.Int64  `tfsdk:"max_concurrent_tasks"`
	SkillIDs           types.Set    `tfsdk:"skill_ids"`
	DeletionProtection types.Bool   `tfsdk:"deletion_protection"`

	// The settings in agent_settings.go.
	ConversationStarters     types.List   `tfsdk:"conversation_starters"`
	ServiceTier              types.String `tfsdk:"service_tier"`
	ToolDetailsVisibility    types.String `tfsdk:"tool_details_visibility"`
	ComposioToolkitAllowlist types.Set    `tfsdk:"composio_toolkit_allowlist"`
	RuntimeConfig            types.String `tfsdk:"runtime_config"`
}

func (r *agentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (r *agentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An AI agent in the Multica workspace. Destroying the resource archives the agent, and Multica cancels the agent's pending and running tasks. Multica has no hard delete for agents.",
		Attributes: map[string]schema.Attribute{
			"deletion_protection": deletionProtectionAttribute("agent"),
			"id":                  idAttribute("agent"),
			"name": schema.StringAttribute{
				Description: "Display name, unique within the workspace.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Short free-text summary shown in the UI." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"avatar_url": schema.StringAttribute{
				Description: "URL of the agent's picture, for example the `url` of a `multica_file`. " +
					"Left unset, Terraform does not manage it, so a change made in Multica is kept; a new agent gets an emoji from Multica. " +
					"Removing a configured URL leaves the avatar as it is. " +
					"Sensitive because a URL to a private upload carries its download signature.",
				Optional:  true,
				Sensitive: true,
			},
			"instructions": schema.StringAttribute{
				Description: "The agent's system prompt." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` clears it." +
					" Set it to keep the prompt in code: the next apply then undoes a change made in Multica.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"runtime_id": schema.StringAttribute{
				Description: "UUID of the runtime the agent runs on.",
				Required:    true,
			},
			"model": schema.StringAttribute{
				Description: "Model ID the runtime uses. Empty means the runtime default." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` resets it to the runtime default." +
					" Multica may clear it when `runtime_id` moves to another provider.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"thinking_level": schema.StringAttribute{
				Description: "Reasoning-effort setting. Empty means the runtime default. Valid values depend on the runtime." +
					" Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` resets it to the runtime default.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"custom_args": schema.ListAttribute{
				Description: "Extra command-line arguments passed to the agent CLI, as a whole list. Left unset, the arguments on the server are not managed; `[]` removes every argument. " +
					"When the server redacts the arguments, a refresh may not show them as drift.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"custom_env": schema.MapAttribute{
				Description: "Environment variables of the agent. This is the whole set: a variable missing here is removed from the agent. " +
					"Left unset, the variables on the server are not managed and not read; `{}` removes every variable. " +
					"While the attribute is managed, reading the variables is recorded in the workspace audit log.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Sensitive:   true,
			},
			"custom_env_wo": schema.MapAttribute{
				Description: "The same variables as `custom_env`, but write-only: Terraform sends them and never stores them in state or plan. " +
					"The provider does not read them back, so a change made outside Terraform is not detected. " +
					"Left unset and without `custom_env`, the variables on the server are not managed. " +
					"Needs Terraform 1.11 or OpenTofu 1.11, and `custom_env_wo_version`. Conflicts with `custom_env`.",
				ElementType: types.StringType,
				Optional:    true,
				Sensitive:   true,
				WriteOnly:   true,
			},
			"custom_env_wo_version": writeOnlyVersionAttribute("custom_env_wo"),
			"mcp_config": schema.StringAttribute{
				Description: "MCP server configuration, as a JSON document. Use `jsonencode` to write it. " +
					"Left unset, the configuration on the server is not managed; `jsonencode(null)` removes it.",
				Optional:  true,
				Computed:  true,
				Sensitive: true,
			},
			"mcp_config_wo": schema.StringAttribute{
				Description: "The same document as `mcp_config`, but write-only: Terraform sends it and never stores it in state or plan. " +
					"The provider does not read it back, so a change made outside Terraform is not detected. " +
					"It is sent again only when `mcp_config_wo_version` changes. " +
					"Left unset and without `mcp_config`, the configuration on the server is not managed. " +
					"Needs Terraform 1.11 or OpenTofu 1.11, and `mcp_config_wo_version`. Conflicts with `mcp_config`.",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
			},
			"mcp_config_wo_version": writeOnlyVersionAttribute("mcp_config_wo"),
			"visibility": schema.StringAttribute{
				Validators: []validator.String{stringvalidator.OneOf(visibilityPrivate, visibilityWorkspace)},
				Description: "Who may invoke the agent: `private` (only its owner) or `workspace` (every workspace member). " +
					"Deprecated: use `permission_mode` and `invocation_targets`, which can also name single members and teams. " +
					"Setting it replaces any allow-list on the server, and the plan shows that change. " +
					"Left unset, it follows `permission_mode` and `invocation_targets`: with neither of them the permission on the server is not managed. Conflicts with `permission_mode` and `invocation_targets`.",
				Optional:           true,
				Computed:           true,
				DeprecationMessage: "Use permission_mode and invocation_targets instead. visibility cannot express an allow-list of single members or teams.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"permission_mode": schema.StringAttribute{
				Validators: []validator.String{stringvalidator.OneOf(permissionModePrivate, permissionModePublicTo)},
				Description: "Who may invoke the agent: `private` (only its owner) or `public_to` (the members and teams in `invocation_targets`). " +
					"Left unset, it follows the other permission settings: with no `invocation_targets` or `visibility` the mode on the server is not managed, `invocation_targets` implies `public_to`, and `visibility` sets the mode that matches it. " +
					"Only the agent's owner may change it; applying a change as anyone else fails.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"invocation_targets": schema.SetNestedAttribute{
				Description: "Authoritative. The allow-list of a `public_to` agent, as a whole set. Setting it without `permission_mode` implies `public_to`. Cannot be set with `permission_mode = \"private\"`. " +
					"Left unset, it follows the permission settings: with no `permission_mode` or `visibility` the allow-list on the server is not managed, " +
					"`permission_mode = \"private\"` or `visibility = \"private\"` clears it, `visibility = \"workspace\"` sets a single `workspace` target, " +
					"and `permission_mode = \"public_to\"` is rejected, since it needs at least one target. An empty set is rejected.",
				Optional: true,
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Description: "Who the target covers: `workspace` (every workspace member), `member` (one member) or `team` (every member of one team).",
							Required:    true,
							Validators:  []validator.String{stringvalidator.OneOf(targetTypeWorkspace, targetTypeMember, targetTypeTeam)},
						},
						"id": schema.StringAttribute{
							Description: "For `member`, the member's user UUID (`user_id` of the `multica_workspace_member` data source); for `team`, the team UUID. Not set for `workspace`.",
							Optional:    true,
						},
					},
				},
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"max_concurrent_tasks": schema.Int64Attribute{
				Description: fmt.Sprintf("How many tasks the agent runs at once, from %d to %d. Left unset, Terraform does not manage it, so a change made in Multica is kept; a new agent gets the server's default.", client.MinMaxConcurrentTasks, client.MaxMaxConcurrentTasks),
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"skill_ids": schema.SetAttribute{
				Description: "Authoritative. UUIDs of the workspace skills bound to the agent. This is the whole set: a skill missing here is unbound from the agent. " +
					"Left unset, the bindings on the server are not managed; `[]` unbinds every skill.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
	for name, attribute := range agentSettingsAttributes() {
		resp.Schema.Attributes[name] = attribute
	}
}

func (r *agentResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *agentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = providerClient(req.ProviderData, &resp.Diagnostics)
}

func (r *agentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config agentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	validatePermissionConfig(ctx, config, &resp.Diagnostics)
	validateAgentSettings(ctx, config, &resp.Diagnostics)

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

	validateWriteOnly(config.CustomEnv, config.CustomEnvWO, config.CustomEnvWOVersion, "custom_env", &resp.Diagnostics)
	validateWriteOnly(config.McpConfig, config.McpConfigWO, config.McpConfigWOVersion, "mcp_config", &resp.Diagnostics)

	// The value is a secret, so the diagnostic does not quote it.
	mcpConfigPath, mcpConfig := path.Root("mcp_config"), config.McpConfig
	if !config.McpConfigWO.IsNull() {
		mcpConfigPath, mcpConfig = path.Root("mcp_config_wo"), config.McpConfigWO
	}
	if isKnown(mcpConfig) && !json.Valid([]byte(mcpConfig.ValueString())) {
		resp.Diagnostics.AddAttributeError(
			mcpConfigPath,
			"Invalid MCP configuration",
			"The MCP configuration is not a valid JSON document. Write it with jsonencode.",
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
	checkToolDetailsVisibilitySupported(r.client, config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	// Left unset, custom_env keeps what state holds: null when it was never
	// managed, so Read never fetches the variables. It is null too when the
	// write-only variables are set, which keeps them out of state.
	if config.CustomEnv.IsNull() {
		plan.CustomEnv = types.MapNull(types.StringType)
		if !req.State.Raw.IsNull() && config.CustomEnvWO.IsNull() {
			resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("custom_env"), &plan.CustomEnv)...)
		}
	}
	// Left unset, mcp_config keeps what state holds, so the document on the
	// server is not written; on create it is unknown until the server
	// answers. It is null when the write-only document is set, which keeps
	// it out of state.
	switch {
	case !config.McpConfig.IsNull():
	case !config.McpConfigWO.IsNull():
		plan.McpConfig = types.StringNull()
	case !req.State.Raw.IsNull():
		// After the write-only document, state holds null, not the server's
		// document: leave it unknown so the update response fills it.
		var woVersion types.Int64
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("mcp_config_wo_version"), &woVersion)...)
		if woVersion.IsNull() {
			resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("mcp_config"), &plan.McpConfig)...)
		}
	}
	// Left unset, model keeps what state holds, unless the runtime changes:
	// Multica then clears a model the new provider cannot run.
	if config.Model.IsNull() && !req.State.Raw.IsNull() {
		var runtimeID types.String
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("runtime_id"), &runtimeID)...)
		if !plan.RuntimeID.Equal(runtimeID) {
			plan.Model = types.StringUnknown()
		}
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
	// Left unset, no arguments are sent: the server stores none.
	resp.Diagnostics.Append(config.CustomArgs.ElementsAs(ctx, &customArgs, false)...)
	var customEnv map[string]string
	resp.Diagnostics.Append(customEnvToSend(plan, config).ElementsAs(ctx, &customEnv, false)...)
	var skillIDs []client.SkillID
	// Left unset, no bindings are sent: the skills are not managed.
	resp.Diagnostics.Append(config.SkillIDs.ElementsAs(ctx, &skillIDs, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.CreateAgentRequest{
		Name:          plan.Name.ValueString(),
		Description:   config.Description.ValueString(),
		Instructions:  config.Instructions.ValueString(),
		AvatarURL:     plan.AvatarURL.ValueStringPointer(),
		RuntimeID:     client.RuntimeID(plan.RuntimeID.ValueString()),
		Model:         config.Model.ValueString(),
		ThinkingLevel: config.ThinkingLevel.ValueString(),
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
	if mcpConfig := mcpConfigToSend(config); !mcpConfig.IsNull() {
		request.McpConfig = json.RawMessage(mcpConfig.ValueString())
	}
	// Unknown means the user did not set it; the server then uses its default.
	if isKnown(plan.MaxConcurrentTasks) {
		request.MaxConcurrentTasks = int32(plan.MaxConcurrentTasks.ValueInt64())
	}
	resp.Diagnostics.Append(addAgentSettingsToCreate(ctx, config, &request)...)
	if resp.Diagnostics.HasError() {
		return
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
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
	if resp.Diagnostics.HasError() {
		return
	}
	checkComposioAllowlistApplied(config, plan, agent.ID, &resp.Diagnostics)

	// The agent is in state, so a failure here leaves it tainted, not orphaned.
	resp.Diagnostics.Append(r.setToolDetailsVisibilityAfterCreate(ctx, config, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: plan.ID})...)
}

func (r *agentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state agentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	defaultDeletionProtectionIfNull(&state.DeletionProtection)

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

	// Reading the env is audited by the server and needs more permission than
	// reading the agent, so it is skipped when there is nothing to compare:
	// the variables are write-only, not managed, or none on the agent.
	switch {
	// The version is set exactly when custom_env_wo is (validateWriteOnly).
	case !state.CustomEnvWOVersion.IsNull(): // write-only: never read back
	case state.CustomEnv.IsNull(): // never managed: not read
	case agent.HasCustomEnv:
		env, err := r.client.Agents.GetEnv(ctx, id)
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
	default:
		state.CustomEnv = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
}

func (r *agentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The name and runtime are always sent; an optional attribute only when
	// the configuration sets it, so the server keeps a value set in Multica.
	name := plan.Name.ValueString()
	runtimeID := client.RuntimeID(plan.RuntimeID.ValueString())
	request := client.UpdateAgentRequest{
		Name:          &name,
		Description:   config.Description.ValueStringPointer(),
		Instructions:  config.Instructions.ValueStringPointer(),
		AvatarURL:     plan.AvatarURL.ValueStringPointer(),
		RuntimeID:     &runtimeID,
		Model:         config.Model.ValueStringPointer(),
		ThinkingLevel: config.ThinkingLevel.ValueStringPointer(),

		MaxConcurrentTasks: int32Pointer(config.MaxConcurrentTasks),
	}
	// Left unset, mcp_config is not sent and the server keeps its document.
	// The write-only document is sent again only when its version changes.
	sendMcpConfig := !config.McpConfig.IsNull() || !plan.McpConfigWOVersion.Equal(state.McpConfigWOVersion)
	if value := mcpConfigToSend(config); sendMcpConfig && !value.IsNull() {
		mcpConfig := json.RawMessage(value.ValueString())
		request.McpConfig = &mcpConfig
	}
	// Left unset, custom_args is not sent and the server keeps its arguments.
	if !config.CustomArgs.IsNull() {
		var customArgs []string
		resp.Diagnostics.Append(config.CustomArgs.ElementsAs(ctx, &customArgs, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		request.CustomArgs = &customArgs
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
	resp.Diagnostics.Append(addAgentSettingsToUpdate(ctx, config, &request)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := client.AgentID(state.ID.ValueString())

	// The update takes up to three writes. When one fails after another
	// succeeded, state is saved with what the server now holds, so the next
	// plan shows only what is left to do. written tracks that.
	written := state

	// The skill bindings have their own endpoint, which replaces them all.
	// Their order around the update matters when the runtime changes: a
	// runtime without skill support (Qoder Cloud) refuses an agent that has
	// bindings, and refuses new bindings while the agent is on it. So an
	// empty set is applied before the update and any other set after it.
	// Left unset, the bindings are not managed and never written.
	skillsChanged := !config.SkillIDs.IsNull() && !plan.SkillIDs.Equal(state.SkillIDs)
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
		resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
		resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: written.ID})...)
		return
	}

	// applyAgent keeps these planned values when the response means the
	// same or redacts them; every other attribute comes from the response.
	written.AvatarURL = plan.AvatarURL
	written.CustomArgs = plan.CustomArgs
	written.McpConfig = plan.McpConfig
	written.RuntimeConfig = plan.RuntimeConfig
	// McpConfigWOVersion must be set before applyAgent: it is what keeps the
	// server's mcp_config, secret included, out of state.
	written.McpConfigWOVersion = plan.McpConfigWOVersion
	resp.Diagnostics.Append(applyAgent(ctx, &written, agent)...)
	if request.Permission != nil {
		checkPermissionApplied(plan, written, id, &resp.Diagnostics)
	}
	checkComposioAllowlistApplied(config, written, id, &resp.Diagnostics)

	// The env has its own endpoint, which replaces every variable at once.
	// Write-only variables are sent again only when their version changes.
	// Left unset, custom_env is not managed and never written.
	envChanged := !config.CustomEnv.IsNull() && !plan.CustomEnv.Equal(state.CustomEnv)
	envConfigured := !config.CustomEnv.IsNull() || !config.CustomEnvWO.IsNull()
	versionChanged := !plan.CustomEnvWOVersion.Equal(state.CustomEnvWOVersion)
	if versionChanged && !envConfigured {
		// custom_env_wo was removed with its version: the env is no longer
		// managed, so only state changes. Sending the null env would delete
		// every variable on the agent, including those set in the UI.
		written.CustomEnvWOVersion = plan.CustomEnvWOVersion
	}
	if envConfigured && (envChanged || versionChanged) {
		// Each write is judged by its own diagnostics: a permission the
		// server ignored is already reported, and must not stop the rest.
		var customEnv map[string]string
		envDiags := customEnvToSend(plan, config).ElementsAs(ctx, &customEnv, false)
		resp.Diagnostics.Append(envDiags...)
		if envDiags.HasError() {
			resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
			resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: written.ID})...)
			return
		}
		if err := r.client.Agents.SetEnv(ctx, id, customEnv); err != nil {
			resp.Diagnostics.AddError(
				"Unable to update agent environment",
				fmt.Sprintf("Setting the environment variables of agent %q failed: %s. Only the agent's owner or a workspace admin may set them.", id, err),
			)
			resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
			resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: written.ID})...)
			return
		}
		written.CustomEnv = plan.CustomEnv
		written.CustomEnvWOVersion = plan.CustomEnvWOVersion
	}

	if skillsChanged && !clearingSkills {
		skillDiags := r.setSkills(ctx, id, plan.SkillIDs)
		resp.Diagnostics.Append(skillDiags...)
		if skillDiags.HasError() {
			resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
			resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: written.ID})...)
			return
		}
		written.SkillIDs = plan.SkillIDs
	}

	// deletion_protection lives only in state. It changes only when the apply
	// reported no error, such as an ignored permission, so a failed apply
	// never lifts the protection.
	if !resp.Diagnostics.HasError() {
		written.DeletionProtection = plan.DeletionProtection
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &written)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: written.ID})...)
}

func (r *agentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state agentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	checkDeletionProtection(state.DeletionProtection, "agent", state.ID.ValueString(), &resp.Diagnostics)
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
			"Unable to delete agent",
			fmt.Sprintf("Archiving agent %q in Multica failed: %s. Only the agent's owner or a workspace admin may archive it.", id, err),
		)
	}
}

func (r *agentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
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

// applyAgent copies what the server returned into model. It leaves
// custom_env alone: the agent response does not carry it.
//
// A value the server hides from this caller (redacted custom_args or
// mcp_config) keeps what model already holds, and so does a write-only
// mcp_config_wo, which state never holds.
func applyAgent(ctx context.Context, model *agentModel, agent *client.Agent) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(string(agent.ID))
	model.Name = types.StringValue(agent.Name)
	model.Description = types.StringValue(agent.Description)
	model.Instructions = types.StringValue(agent.Instructions)
	// Left unset, the avatar is not managed: the server's stays out of
	// state, and Update sends nothing.
	if !model.AvatarURL.IsNull() {
		model.AvatarURL = avatarURLValue(model.AvatarURL, agent.AvatarURL)
	}
	model.RuntimeID = types.StringValue(string(agent.RuntimeID))
	model.Model = types.StringValue(agent.Model)
	model.ThinkingLevel = types.StringValue(agent.ThinkingLevel)
	model.PermissionMode = types.StringValue(string(agent.PermissionMode))
	invocationTargets, targetDiags := invocationTargetsValue(agent.InvocationTargets)
	diags.Append(targetDiags...)
	model.InvocationTargets = invocationTargets
	model.Visibility = visibilityFor(model.PermissionMode, model.InvocationTargets)
	model.MaxConcurrentTasks = types.Int64Value(int64(agent.MaxConcurrentTasks))

	// Empty, not nil: a nil slice would make a null set, and state holds
	// the server's bindings even when the configuration leaves them unset.
	skillIDs := []string{}
	for _, skill := range agent.Skills {
		skillIDs = append(skillIDs, string(skill.ID))
	}
	skillIDsValue, setDiags := types.SetValueFrom(ctx, types.StringType, skillIDs)
	diags.Append(setDiags...)
	model.SkillIDs = skillIDsValue

	diags.Append(applyAgentSettings(ctx, model, agent)...)

	if agent.CustomArgsRedacted {
		// Unset custom_args is unknown on create; state never holds unknown.
		if model.CustomArgs.IsUnknown() {
			model.CustomArgs = types.ListNull(types.StringType)
		}
	} else {
		// Empty, not nil: a nil slice would make a null list, and state holds
		// the server's arguments even when the configuration leaves them unset.
		customArgs := []string{}
		customArgs = append(customArgs, agent.CustomArgs...)
		customArgsValue, listDiags := types.ListValueFrom(ctx, types.StringType, customArgs)
		diags.Append(listDiags...)
		model.CustomArgs = customArgsValue
	}

	// The version is set exactly when mcp_config_wo is (validateWriteOnly).
	if !agent.McpConfigRedacted && model.McpConfigWOVersion.IsNull() {
		model.McpConfig = mcpConfigValue(model.McpConfig, agent.McpConfig)
	}
	// Unset mcp_config is unknown on create; state never holds unknown.
	if model.McpConfig.IsUnknown() {
		model.McpConfig = types.StringNull()
	}

	return diags
}

// customEnvToSend is the env to send: custom_env from plan, or the write-only
// custom_env_wo, which only config holds.
func customEnvToSend(plan, config agentModel) types.Map {
	if plan.CustomEnv.IsNull() {
		return config.CustomEnvWO
	}
	return plan.CustomEnv
}

// mcpConfigToSend is the MCP configuration to send: mcp_config or the
// write-only mcp_config_wo, as config sets them. Null means none is sent.
func mcpConfigToSend(config agentModel) types.String {
	if config.McpConfig.IsNull() {
		return config.McpConfigWO
	}
	return config.McpConfig
}

// mcpConfigValue returns the mcp_config attribute for the JSON the server
// returned. The server stores the document as JSONB, which reorders keys and
// drops whitespace, so when the document means the same as the current value
// the current value is kept. Otherwise every apply would show a change.
func mcpConfigValue(current types.String, returned json.RawMessage) types.String {
	trimmed := bytes.TrimSpace(returned)
	if len(trimmed) == 0 {
		trimmed = []byte("null")
	}
	// A configured jsonencode(null) is kept, as the server returns no document.
	if isKnown(current) && sameJSON([]byte(current.ValueString()), trimmed) {
		return current
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return types.StringNull()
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

// listAgents is the lister of multica_agent.
func listAgents(ctx context.Context, c *client.Client) ([]listedObject, error) {
	agents, err := c.Agents.List(ctx)
	if err != nil {
		return nil, err
	}
	objects := make([]listedObject, 0, len(agents))
	for _, agent := range agents {
		if agent.ArchivedAt == nil {
			objects = append(objects, idObject(string(agent.ID), agent.Name))
		}
	}
	return objects, nil
}
