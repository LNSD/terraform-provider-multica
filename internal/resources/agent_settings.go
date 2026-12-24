package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// The agent settings in this file are each managed only when the
// configuration sets them: left unset, the provider never writes them and
// state follows the server.

// Limits the server puts on conversation starters
// (maxAgentConversationStarters, maxAgentConversationStarterLabel and
// maxAgentConversationStarterLength upstream).
const (
	maxConversationStarters            = 3
	conversationStarterLabelMaxLength  = 80
	conversationStarterPromptMaxLength = 4000
)

// runtimeConfigTokenMask is what the server returns in place of
// runtime_config.gateway.token (runtimeConfigGatewayTokenMask upstream).
const runtimeConfigTokenMask = "***"

// toolDetailsVisibilities are the values the server accepts for
// tool_details_visibility.
var toolDetailsVisibilities = []string{string(client.ToolDetailsEveryone), string(client.ToolDetailsRestricted)}

// conversationStarterModel maps a conversation_starters element.
type conversationStarterModel struct {
	Label  types.String `tfsdk:"label"`
	Prompt types.String `tfsdk:"prompt"`
}

// conversationStarterType is the object type of a conversation_starters
// element.
var conversationStarterType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"label":  types.StringType,
	"prompt": types.StringType,
}}

// agentSettingsAttributes returns the schema of the agent settings.
func agentSettingsAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"conversation_starters": schema.ListNestedAttribute{
			Description: fmt.Sprintf("Suggested first messages shown in the agent's chat, at most %d, as a whole list. "+
				"Left unset, the starters on the server are not managed; `[]` removes them, and clients then show their own suggestions.", maxConversationStarters),
			Optional: true,
			Computed: true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"label": schema.StringAttribute{
						Description: fmt.Sprintf("Short text on the suggestion chip, at most %d characters.", conversationStarterLabelMaxLength),
						Required:    true,
					},
					"prompt": schema.StringAttribute{
						Description: fmt.Sprintf("Message sent when the suggestion is picked, at most %d characters.", conversationStarterPromptMaxLength),
						Required:    true,
					},
				},
			},
			PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
		},
		"service_tier": schema.StringAttribute{
			Description: "Service tier the runtime requests from its model provider, an ID from the Codex catalog. " +
				"Left unset, Terraform does not manage it, so a change made in Multica is kept; `\"\"` resets it to the default.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"tool_details_visibility": schema.StringAttribute{
			Validators: []validator.String{stringvalidator.OneOf(toolDetailsVisibilities...)},
			Description: fmt.Sprintf("Who may read the inputs and outputs of the agent's tool calls: `%s` or `%s`. "+
				"Left unset, Terraform does not manage it, so a change made in Multica is kept. Only a person may change it, so applying it with an agent's task token fails. "+
				"Requires Multica %s or later.", client.ToolDetailsEveryone, client.ToolDetailsRestricted, client.ToolDetailsVisibilitySince.Original()),
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"composio_toolkit_allowlist": schema.SetAttribute{
			Description: "Composio toolkit slugs, in lower case, the agent may use through its owner's Composio connections. " +
				"Left unset, the list on the server is not managed; `[]` allows no toolkit. " +
				"Only the agent's owner may change it, and only while the server's Composio integration is on: the server ignores it otherwise, and the apply fails.",
			ElementType:   types.StringType,
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
		},
		"runtime_config": schema.StringAttribute{
			Description: "Runtime-specific configuration, as a JSON object. Use `jsonencode` to write it. " +
				"Left unset, the configuration on the server is not managed; `jsonencode({})` removes it. " +
				"Sensitive because it can hold a gateway token, which the server returns masked.",
			Optional:      true,
			Computed:      true,
			Sensitive:     true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
	}
}

// validateAgentSettings rejects at plan time the agent settings the server
// would refuse or change.
func validateAgentSettings(ctx context.Context, config agentModel, diags *diag.Diagnostics) {
	if isKnown(config.ConversationStarters) {
		var starters []conversationStarterModel
		diags.Append(config.ConversationStarters.ElementsAs(ctx, &starters, false)...)
		if len(starters) > maxConversationStarters {
			diags.AddAttributeError(
				path.Root("conversation_starters"),
				"Too many conversation starters",
				fmt.Sprintf("Multica accepts at most %d conversation starters, but the configuration sets %d.", maxConversationStarters, len(starters)),
			)
		}
		for i, starter := range starters {
			at := path.Root("conversation_starters").AtListIndex(i)
			validateStarterText(starter.Label, at, "label", conversationStarterLabelMaxLength, diags)
			validateStarterText(starter.Prompt, at, "prompt", conversationStarterPromptMaxLength, diags)
		}
	}

	if isKnown(config.ComposioToolkitAllowlist) {
		for _, element := range config.ComposioToolkitAllowlist.Elements() {
			slug, ok := element.(types.String)
			if !ok || !isKnown(slug) {
				continue
			}
			// The server lower-cases and trims each slug, which would show
			// as a change on every plan.
			value := slug.ValueString()
			if value == "" || value != strings.ToLower(strings.TrimSpace(value)) {
				diags.AddAttributeError(
					path.Root("composio_toolkit_allowlist"),
					"Invalid Composio toolkit slug",
					fmt.Sprintf("The toolkit slug %q is not a non-empty lower-case slug without surrounding spaces.", value),
				)
			}
		}
	}

	// The value can hold a token, so the diagnostic does not quote it.
	checkJSONObject(config.RuntimeConfig, "runtime_config", diags)
}

// validateStarterText rejects the label or prompt, named by attribute, of
// the conversation starter at starter when the server would refuse it (empty
// or too long) or trim it. The details name the attribute because OpenTofu
// does not show the path of a nested one.
func validateStarterText(value types.String, starter path.Path, attribute string, maxLength int, diags *diag.Diagnostics) {
	if !isKnown(value) {
		return
	}
	at := starter.AtName(attribute)
	text := value.ValueString()
	length := utf8.RuneCountInString(text)
	switch {
	case strings.TrimSpace(text) == "":
		diags.AddAttributeError(
			at,
			"Empty conversation starter",
			"A conversation starter needs a label and a prompt that are not blank.",
		)
	case hasSurroundingSpace(text) && attribute == "label":
		diags.AddAttributeError(
			at,
			"Invalid conversation starter",
			surroundingSpaceDetail(fmt.Sprintf("label %q", text)),
		)
	case hasSurroundingSpace(text):
		diags.AddAttributeError(
			at,
			"Invalid conversation starter",
			surroundingSpaceDetail(attribute)+heredocHint,
		)
	case length > maxLength:
		diags.AddAttributeError(
			at,
			"Invalid conversation starter",
			lengthLimitDetail(attribute, length, maxLength),
		)
	}
}

// checkToolDetailsVisibilitySupported rejects tool_details_visibility on a
// server too old to have it.
func checkToolDetailsVisibilitySupported(c *client.Client, config agentModel, diags *diag.Diagnostics) {
	// A nil client is an unconfigured provider.
	if c == nil || config.ToolDetailsVisibility.IsNull() || c.Supports(client.ToolDetailsVisibilitySince) {
		return
	}
	diags.AddAttributeError(
		path.Root("tool_details_visibility"),
		"Attribute needs a newer Multica server",
		fmt.Sprintf("tool_details_visibility needs Multica %s or later, and the server runs %s. Remove the attribute or upgrade the server.",
			client.ToolDetailsVisibilitySince.Original(), c.ServerVersion()),
	)
}

// conversationStartersToSend converts configured starters for a request.
func conversationStartersToSend(ctx context.Context, value types.List) ([]client.ConversationStarter, diag.Diagnostics) {
	var models []conversationStarterModel
	diags := value.ElementsAs(ctx, &models, false)
	// Empty, not nil: an update sends [] to remove every starter.
	starters := []client.ConversationStarter{}
	for _, model := range models {
		starters = append(starters, client.ConversationStarter{Label: model.Label.ValueString(), Prompt: model.Prompt.ValueString()})
	}
	return starters, diags
}

// addAgentSettingsToCreate adds the configured settings the create request
// carries. tool_details_visibility is not one of them: the server only takes
// it on update.
func addAgentSettingsToCreate(ctx context.Context, config agentModel, request *client.CreateAgentRequest) diag.Diagnostics {
	var diags diag.Diagnostics
	if !config.ConversationStarters.IsNull() {
		starters, startersDiags := conversationStartersToSend(ctx, config.ConversationStarters)
		diags.Append(startersDiags...)
		request.ConversationStarters = starters
	}
	request.ServiceTier = config.ServiceTier.ValueString()
	if !config.ComposioToolkitAllowlist.IsNull() {
		diags.Append(config.ComposioToolkitAllowlist.ElementsAs(ctx, &request.ComposioToolkitAllowlist, false)...)
	}
	if !config.RuntimeConfig.IsNull() {
		request.RuntimeConfig = json.RawMessage(config.RuntimeConfig.ValueString())
	}
	return diags
}

// addAgentSettingsToUpdate adds the configured settings to an update request.
func addAgentSettingsToUpdate(ctx context.Context, config agentModel, request *client.UpdateAgentRequest) diag.Diagnostics {
	var diags diag.Diagnostics
	if !config.ConversationStarters.IsNull() {
		starters, startersDiags := conversationStartersToSend(ctx, config.ConversationStarters)
		diags.Append(startersDiags...)
		request.ConversationStarters = &starters
	}
	request.ServiceTier = config.ServiceTier.ValueStringPointer()
	request.ToolDetailsVisibility = (*client.ToolDetailsVisibility)(config.ToolDetailsVisibility.ValueStringPointer())
	if !config.ComposioToolkitAllowlist.IsNull() {
		// Empty, not nil: sends the configured [] rather than null (see
		// client.UpdateAgentRequest.ComposioToolkitAllowlist).
		allowlist := []string{}
		diags.Append(config.ComposioToolkitAllowlist.ElementsAs(ctx, &allowlist, false)...)
		request.ComposioToolkitAllowlist = &allowlist
	}
	if !config.RuntimeConfig.IsNull() {
		request.RuntimeConfig = json.RawMessage(config.RuntimeConfig.ValueString())
	}
	return diags
}

// applyAgentSettings copies the settings the server returned into model.
func applyAgentSettings(ctx context.Context, model *agentModel, agent *client.Agent) diag.Diagnostics {
	var diags diag.Diagnostics

	starters := []attr.Value{}
	for _, starter := range agent.ConversationStarters {
		starters = append(starters, types.ObjectValueMust(conversationStarterType.AttrTypes, map[string]attr.Value{
			"label":  types.StringValue(starter.Label),
			"prompt": types.StringValue(starter.Prompt),
		}))
	}
	startersValue, listDiags := types.ListValue(conversationStarterType, starters)
	diags.Append(listDiags...)
	model.ConversationStarters = startersValue

	model.ServiceTier = types.StringValue(agent.ServiceTier)

	// A server older than ToolDetailsVisibilitySince does not send it.
	model.ToolDetailsVisibility = types.StringNull()
	if agent.ToolDetailsVisibility != "" {
		model.ToolDetailsVisibility = types.StringValue(string(agent.ToolDetailsVisibility))
	}

	if agent.ComposioToolkitAllowlistRedacted {
		// Hidden from a caller who does not own the agent: keep what model
		// holds. Unset on create it is unknown; state never holds unknown.
		if model.ComposioToolkitAllowlist.IsUnknown() {
			model.ComposioToolkitAllowlist = types.SetNull(types.StringType)
		}
	} else {
		// The server omits an empty list, so absent reads as empty.
		allowlist := agent.ComposioToolkitAllowlist
		if allowlist == nil {
			allowlist = []string{}
		}
		allowlistValue, setDiags := types.SetValueFrom(ctx, types.StringType, allowlist)
		diags.Append(setDiags...)
		model.ComposioToolkitAllowlist = allowlistValue
	}

	model.RuntimeConfig = runtimeConfigValue(model.RuntimeConfig, agent.RuntimeConfig)
	return diags
}

// runtimeConfigValue returns the runtime_config attribute for the JSON the
// server returned. The current value is kept when it means the same, as for
// mcp_config, and also when the only difference is the gateway token the
// server masks.
func runtimeConfigValue(current types.String, returned json.RawMessage) types.String {
	if len(returned) == 0 || string(returned) == "null" {
		returned = json.RawMessage("{}")
	}
	if isKnown(current) && (sameJSON([]byte(current.ValueString()), returned) || sameJSON(maskGatewayToken(current.ValueString()), returned)) {
		return current
	}
	return types.StringValue(string(returned))
}

// maskGatewayToken returns document with a non-empty gateway.token replaced
// by the mask the server returns, or document unchanged.
func maskGatewayToken(document string) []byte {
	var root map[string]any
	if err := json.Unmarshal([]byte(document), &root); err != nil {
		return []byte(document)
	}
	gateway, ok := root["gateway"].(map[string]any)
	if !ok {
		return []byte(document)
	}
	if token, _ := gateway["token"].(string); token == "" {
		return []byte(document)
	}
	gateway["token"] = runtimeConfigTokenMask
	masked, err := json.Marshal(root)
	if err != nil {
		return []byte(document)
	}
	return masked
}

// checkComposioAllowlistApplied fails the apply when the server ignored a
// configured Composio allow-list, which it does without an error for anyone
// but the agent's owner and while its Composio integration is off.
func checkComposioAllowlistApplied(config, result agentModel, id client.AgentID, diags *diag.Diagnostics) {
	if config.ComposioToolkitAllowlist.IsNull() || config.ComposioToolkitAllowlist.Equal(result.ComposioToolkitAllowlist) {
		return
	}
	diags.AddAttributeError(
		path.Root("composio_toolkit_allowlist"),
		"Composio toolkit allow-list not changed",
		fmt.Sprintf("Multica did not change the Composio toolkit allow-list of agent %q. The server ignores the change unless it comes from the agent's owner "+
			"and its Composio integration (feature flag composio_mcp_apps) is on. "+
			"Apply as the owner, or remove composio_toolkit_allowlist from the configuration to leave the list as it is.", id),
	)
}

// setToolDetailsVisibilityAfterCreate applies a configured
// tool_details_visibility to a new agent, which the create request cannot
// carry. model holds the created agent and is updated with the response;
// saving state is left to the caller.
func (r *agentResource) setToolDetailsVisibilityAfterCreate(ctx context.Context, config agentModel, model *agentModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if config.ToolDetailsVisibility.IsNull() || config.ToolDetailsVisibility.Equal(model.ToolDetailsVisibility) {
		return diags
	}
	id := client.AgentID(model.ID.ValueString())
	agent, err := r.client.Agents.Update(ctx, id, client.UpdateAgentRequest{ToolDetailsVisibility: (*client.ToolDetailsVisibility)(config.ToolDetailsVisibility.ValueStringPointer())})
	if err != nil {
		diags.AddError(
			"Unable to set agent tool details visibility",
			fmt.Sprintf("Setting tool_details_visibility of the new agent %q failed: %s. Only a person may change it, not an agent's task token.", id, err),
		)
		return diags
	}
	diags.Append(applyAgent(ctx, model, agent)...)
	return diags
}
