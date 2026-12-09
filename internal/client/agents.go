package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hashicorp/go-version"
)

// MinMaxConcurrentTasks and MaxMaxConcurrentTasks bound an agent's
// max_concurrent_tasks; the server refuses values outside them
// (agentconfig.MinMaxConcurrentTasks and MaxMaxConcurrentTasks upstream).
const (
	MinMaxConcurrentTasks = 1
	MaxMaxConcurrentTasks = 50
)

// Agent is an AI agent in the workspace, as the server returns it.
//
// The server never returns the agent's environment variables here, only
// whether it has any (HasCustomEnv). They have their own endpoints (see
// AgentsService.GetEnv and AgentsService.SetEnv).
//
//upstream:type AgentResponse
type Agent struct {
	// ID is the agent's UUID.
	ID AgentID `json:"id"`
	// WorkspaceID is the UUID of the workspace the agent belongs to.
	WorkspaceID WorkspaceID `json:"workspace_id"`
	// RuntimeID is the UUID of the runtime the agent runs on. It is "" when
	// the agent is unbound: its runtime was deleted and it needs a new one
	// before it can run again.
	//
	// The server also sends runtime_bound, which only restates whether this
	// is empty. It is not decoded, so the two cannot disagree.
	RuntimeID RuntimeID `json:"runtime_id"`
	// Name is the display name, unique within the workspace.
	Name string `json:"name"`
	// Description is a short free-text summary shown in the UI.
	Description string `json:"description"`
	// Instructions is the agent's system prompt, written by its owner.
	Instructions string `json:"instructions"`
	// ConversationStarters are suggested first messages shown in chat. An
	// empty list makes clients show their own default suggestions.
	ConversationStarters []ConversationStarter `json:"conversation_starters"`
	// AvatarURL is the agent's picture, or nil for the default avatar.
	AvatarURL *string `json:"avatar_url"`
	// RuntimeMode is copied from the agent's runtime (see Runtime.RuntimeMode).
	RuntimeMode string `json:"runtime_mode"`
	// RuntimeConfig is free-form, runtime-specific JSON configuration.
	RuntimeConfig json.RawMessage `json:"runtime_config"`
	// CustomArgs are extra command-line arguments passed to the agent CLI.
	// Credential-like values are replaced by "****" when CustomArgsRedacted.
	CustomArgs []string `json:"custom_args"`
	// McpConfig is the agent's MCP server configuration as raw JSON. It can
	// hold secrets; see McpConfigRedacted.
	McpConfig json.RawMessage `json:"mcp_config"`
	// HasCustomEnv reports whether the agent has environment variables.
	HasCustomEnv bool `json:"has_custom_env"`
	// McpConfigRedacted reports that the server hid McpConfig from this
	// caller (only the owner and workspace admins see it).
	McpConfigRedacted bool `json:"mcp_config_redacted"`
	// CustomArgsRedacted reports that secret values in CustomArgs were
	// replaced by "****" for this caller. Added in Multica v0.14.0; older
	// servers do not send it, so it reads false.
	//
	//upstream:since v0.14.0
	CustomArgsRedacted bool `json:"custom_args_redacted"`
	// PermissionMode says who may invoke the agent: PermissionModePrivate
	// (owner only) or PermissionModePublicTo (the allow-list in
	// InvocationTargets). The server also sends the legacy visibility
	// field, derived from this one; it is not decoded.
	PermissionMode PermissionMode `json:"permission_mode"`
	// InvocationTargets is the allow-list for a "public_to" agent. Empty for
	// a private agent.
	InvocationTargets []InvocationTarget `json:"invocation_targets"`
	// Status is the agent's live state. Read only.
	Status AgentStatus `json:"status"`
	// MaxConcurrentTasks caps how many tasks the agent runs at once.
	MaxConcurrentTasks int32 `json:"max_concurrent_tasks"`
	// Model is the model ID the runtime uses, or "" for the runtime default.
	Model string `json:"model"`
	// ThinkingLevel is the reasoning-effort setting, or "" for the runtime
	// default. Valid values depend on the runtime.
	ThinkingLevel string `json:"thinking_level"`
	// ServiceTier is the provider service tier, or "" for the default.
	ServiceTier string `json:"service_tier"`
	// ComposioToolkitAllowlist are the Composio toolkit slugs the agent may
	// use, lower case. The server omits the field when the list is empty or
	// unset, when the caller does not own the agent (see
	// ComposioToolkitAllowlistRedacted), and when its Composio integration is
	// off.
	ComposioToolkitAllowlist []string `json:"composio_toolkit_allowlist"`
	// ComposioToolkitAllowlistRedacted reports that the server hid a
	// non-empty ComposioToolkitAllowlist from this caller, who is not the
	// agent's owner.
	ComposioToolkitAllowlistRedacted bool `json:"composio_toolkit_allowlist_redacted"`
	// ToolDetailsVisibility says who may read the inputs and outputs of the
	// agent's tool calls: ToolDetailsEveryone or ToolDetailsRestricted.
	// Added in Multica v0.14.0; older servers do not send it, so it reads "".
	//
	//upstream:since v0.14.0
	ToolDetailsVisibility string `json:"tool_details_visibility"`
	// OwnerID is the UUID of the member who owns the agent.
	OwnerID *MemberID `json:"owner_id"`
	// Skills are the workspace skills bound to the agent. They are changed
	// with PUT /api/agents/{id}/skills, which replaces every binding.
	Skills []AgentSkill `json:"skills"`
	// CreatedAt is when the agent was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is when the agent last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// ArchivedAt is when the agent was archived, or nil while it is active.
	// An archived agent cannot run.
	ArchivedAt *time.Time `json:"archived_at"`
}

// ToolDetailsVisibilitySince is the release that added
// Agent.ToolDetailsVisibility.
var ToolDetailsVisibilitySince = version.Must(version.NewVersion("v0.14.0"))

// The values of Agent.ToolDetailsVisibility.
//
// Upstream: toolDetailsEveryone and toolDetailsRestricted in
// server/internal/handler/tool_details.go.
const (
	// ToolDetailsEveryone lets everyone who can see the agent's runs read
	// its tool calls. The server's default.
	ToolDetailsEveryone = "everyone"
	// ToolDetailsRestricted limits the tool calls to the agent's owner and
	// workspace admins.
	ToolDetailsRestricted = "restricted"
)

// AgentStatus is an agent's live state, reported by the server.
//
// Upstream: the CHECK constraint on agent.status in server/migrations. A
// newer server may report a value not listed here; it decodes unchanged.
type AgentStatus string

const (
	// AgentStatusIdle means the agent is online and has no task.
	AgentStatusIdle AgentStatus = "idle"
	// AgentStatusWorking means the agent is running a task.
	AgentStatusWorking AgentStatus = "working"
	// AgentStatusBlocked means the agent's task waits on something.
	AgentStatusBlocked AgentStatus = "blocked"
	// AgentStatusError means the agent's last task failed.
	AgentStatusError AgentStatus = "error"
	// AgentStatusOffline means the agent's runtime is not connected.
	AgentStatusOffline AgentStatus = "offline"
)

// ConversationStarter is a suggested first message for an agent.
//
//upstream:type AgentConversationStarter
type ConversationStarter struct {
	// Label is the short text shown on the suggestion chip.
	Label string `json:"label"`
	// Prompt is the message sent when the user picks the suggestion.
	Prompt string `json:"prompt"`
}

// AgentSkill is a skill bound to an agent, as listed on Agent.Skills.
//
// Only the fields the provider needs are decoded.
//
//upstream:type AgentSkillSummary
type AgentSkill struct {
	// ID is the skill's UUID.
	ID SkillID `json:"id"`
	// Name is the skill's name.
	Name string `json:"name"`
}

// CreateAgentRequest is the body of POST /api/agents.
//
// Fields mean the same as on Agent. Empty optional fields are omitted, and the
// server applies its defaults. Unlike Agent, which mirrors whatever the
// server sends, request types only allow valid input (see Permission).
//
//upstream:type CreateAgentRequest
type CreateAgentRequest struct {
	// Name is required.
	Name                 string                `json:"name"`
	Description          string                `json:"description,omitempty"`
	Instructions         string                `json:"instructions,omitempty"`
	ConversationStarters []ConversationStarter `json:"conversation_starters,omitempty"`
	AvatarURL            *string               `json:"avatar_url,omitempty"`
	// RuntimeID is required: the runtime the agent runs on.
	RuntimeID     RuntimeID       `json:"runtime_id"`
	RuntimeConfig json.RawMessage `json:"runtime_config,omitempty"`
	// CustomEnv sets the agent's environment variables at creation. After
	// that they can only be changed through /api/agents/{id}/env. Values are
	// secrets.
	CustomEnv  map[string]string `json:"custom_env,omitempty"`
	CustomArgs []string          `json:"custom_args,omitempty"`
	McpConfig  json.RawMessage   `json:"mcp_config,omitempty"`
	// Permission says who may invoke the agent. Nil means private. It is
	// sent as permission_mode and invocation_targets (see MarshalJSON).
	Permission *Permission `json:"-"`
	// MaxConcurrentTasks uses the server default when 0.
	MaxConcurrentTasks int32  `json:"max_concurrent_tasks,omitempty"`
	Model              string `json:"model,omitempty"`
	ThinkingLevel      string `json:"thinking_level,omitempty"`
	ServiceTier        string `json:"service_tier,omitempty"`
	// ComposioToolkitAllowlist is dropped by the server when its Composio
	// integration is off.
	ComposioToolkitAllowlist []string `json:"composio_toolkit_allowlist,omitempty"`
	// SkillIDs are bound in the same transaction that creates the agent.
	SkillIDs []SkillID `json:"skill_ids,omitempty"`
}

// MarshalJSON writes the request with Permission expanded into its two wire
// fields.
func (r CreateAgentRequest) MarshalJSON() ([]byte, error) {
	// createAgentFields has the same fields but not this method, so
	// marshalling it does not call MarshalJSON again.
	type createAgentFields CreateAgentRequest
	return json.Marshal(struct {
		createAgentFields
		permissionJSON
	}{createAgentFields(r), permissionFields(r.Permission)})
}

// UpdateAgentRequest is the body of PUT /api/agents/{id}. Fields mean the
// same as on Agent; a nil field is left unchanged (see the package docs).
//
// Environment variables cannot be changed here: the server rejects a body
// with custom_env. Environment variables and skills have their own
// endpoints (see Agent).
//
//upstream:type UpdateAgentRequest
type UpdateAgentRequest struct {
	Name                 *string                `json:"name,omitempty"`
	Description          *string                `json:"description,omitempty"`
	Instructions         *string                `json:"instructions,omitempty"`
	ConversationStarters *[]ConversationStarter `json:"conversation_starters,omitempty"`
	AvatarURL            *string                `json:"avatar_url,omitempty"`
	RuntimeID            *RuntimeID             `json:"runtime_id,omitempty"`
	// RuntimeConfig is left unchanged when empty.
	RuntimeConfig json.RawMessage  `json:"runtime_config,omitempty"`
	CustomArgs    *[]string        `json:"custom_args,omitempty"`
	McpConfig     *json.RawMessage `json:"mcp_config,omitempty"`
	// Permission replaces who may invoke the agent; nil leaves it
	// unchanged. Only applied when the caller owns the agent; the server
	// ignores it from anyone else.
	Permission         *Permission `json:"-"`
	MaxConcurrentTasks *int32      `json:"max_concurrent_tasks,omitempty"`
	Model              *string     `json:"model,omitempty"`
	// ThinkingLevel: a pointer to "" resets it to the runtime default.
	ThinkingLevel *string `json:"thinking_level,omitempty"`
	// ServiceTier: a pointer to "" resets it to the default.
	ServiceTier *string `json:"service_tier,omitempty"`
	// ComposioToolkitAllowlist replaces the allow-list. A pointer to a nil
	// slice sends null, which stores no list; a pointer to an empty slice
	// stores an empty one. The server reads both back the same (the field
	// absent) and allows no toolkit for either. Only applied when the caller owns
	// the agent and the server's Composio integration is on; the server
	// ignores it otherwise, without an error.
	ComposioToolkitAllowlist *[]string `json:"composio_toolkit_allowlist,omitempty"`
	// ToolDetailsVisibility can only be changed by a person: the server
	// refuses it from an agent's task token.
	//
	//upstream:since v0.14.0
	ToolDetailsVisibility *string `json:"tool_details_visibility,omitempty"`
}

// MarshalJSON writes the request with Permission expanded into its two wire
// fields.
func (r UpdateAgentRequest) MarshalJSON() ([]byte, error) {
	// updateAgentFields has the same fields but not this method, so
	// marshalling it does not call MarshalJSON again.
	type updateAgentFields UpdateAgentRequest
	return json.Marshal(struct {
		updateAgentFields
		permissionJSON
	}{updateAgentFields(r), permissionFields(r.Permission)})
}

// AgentsService is the /api/agents endpoints. Reach it as Client.Agents.
type AgentsService struct {
	client *Client
}

func agentPath(id AgentID) string {
	return "/api/agents/" + url.PathEscape(string(id))
}

// List returns the workspace's active agents.
//
// The response is a JSON array.
//
// GET /api/agents
//
//upstream:handler ListAgents
func (s *AgentsService) List(ctx context.Context) ([]Agent, error) {
	var agents []Agent
	if err := s.client.do(ctx, http.MethodGet, "/api/agents", nil, &agents); err != nil {
		return nil, fmt.Errorf("list agents: %w", err)
	}
	return agents, nil
}

// Get returns one agent by UUID. An unknown ID is a 404 (IsNotFound).
//
// GET /api/agents/{id}
//
//upstream:handler GetAgent
func (s *AgentsService) Get(ctx context.Context, id AgentID) (*Agent, error) {
	var agent Agent
	if err := s.client.do(ctx, http.MethodGet, agentPath(id), nil, &agent); err != nil {
		return nil, fmt.Errorf("get agent %q: %w", id, err)
	}
	return &agent, nil
}

// Create creates an agent owned by the token's member and returns it.
//
// POST /api/agents
//
//upstream:handler CreateAgent
func (s *AgentsService) Create(ctx context.Context, request CreateAgentRequest) (*Agent, error) {
	if err := validatePermission(request.Permission); err != nil {
		return nil, fmt.Errorf("create agent %q: %w", request.Name, err)
	}
	var agent Agent
	if err := s.client.do(ctx, http.MethodPost, "/api/agents", request, &agent); err != nil {
		return nil, fmt.Errorf("create agent %q: %w", request.Name, err)
	}
	return &agent, nil
}

// Update changes the non-nil fields of request and returns the agent.
// Only the owner or a workspace admin may update an agent.
//
// PUT /api/agents/{id}
//
//upstream:handler UpdateAgent
func (s *AgentsService) Update(ctx context.Context, id AgentID, request UpdateAgentRequest) (*Agent, error) {
	if err := validatePermission(request.Permission); err != nil {
		return nil, fmt.Errorf("update agent %q: %w", id, err)
	}
	var agent Agent
	if err := s.client.do(ctx, http.MethodPut, agentPath(id), request, &agent); err != nil {
		return nil, fmt.Errorf("update agent %q: %w", id, err)
	}
	return &agent, nil
}

// Archive archives an agent. Multica has no hard delete for agents, so this
// is how the provider deletes one. An archived agent still answers Get, with
// ArchivedAt set. An unknown ID is a 404 (IsNotFound).
//
// POST /api/agents/{id}/archive
//
//upstream:handler ArchiveAgent
func (s *AgentsService) Archive(ctx context.Context, id AgentID) error {
	if err := s.client.do(ctx, http.MethodPost, agentPath(id)+"/archive", nil, nil); err != nil {
		return fmt.Errorf("archive agent %q: %w", id, err)
	}
	return nil
}

// isAvatarSignature reports whether signature has the shape the server signs
// avatar keys with: an HMAC-SHA256 in unpadded base64url, 43 characters. A
// third-party URL that merely contains /api/avatars/ fails this check.
//
//upstream:func signAvatarKey
func isAvatarSignature(signature string) bool {
	if len(signature) != 43 {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(signature)
	return err == nil
}

// IsServedAvatarURLFor reports whether served is the URL the server returns
// in place of the avatar stored at stored. For an image in private storage
// the server returns /api/avatars/<signature>/<key>, where key is the end of
// the stored URL.
//
//upstream:handler resolveAvatarURL
func IsServedAvatarURLFor(served, stored string) bool {
	_, afterPrefix, found := strings.Cut(served, "/api/avatars/")
	if !found {
		return false
	}
	signature, key, found := strings.Cut(afterPrefix, "/")
	if !found || key == "" || !isAvatarSignature(signature) {
		return false
	}
	return strings.HasSuffix(stored, "/"+key)
}
