//go:build e2e

// Package multicacli runs the upstream `multica` CLI and decodes its JSON
// output into Go types. The e2e suite uses it to read server state through a
// client other than the provider's own.
package multicacli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrNotFound is returned when the CLI reports that the object does not exist.
var ErrNotFound = errors.New("not found")

// exitCodeNotFound is the exit status the CLI uses for a missing object.
const exitCodeNotFound = 4

// CLI runs one `multica` binary against one server and workspace.
type CLI struct {
	// Path is the `multica` executable.
	Path string
	// ServerURL, Token and WorkspaceID are passed to the CLI as environment
	// variables, so no login or config file is needed.
	ServerURL   string
	Token       string
	WorkspaceID string
	// Home is the HOME the CLI runs with. Pointing it at an empty directory
	// keeps the CLI away from the developer's own profiles.
	Home string
}

// Label is the JSON the CLI prints for `multica label get`.
type Label struct {
	ID           string `json:"id"`
	ResourceType string `json:"resource_type"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Color        string `json:"color"`
}

// Project is the JSON the CLI prints for `multica project get`. Optional
// fields are nil when the server has no value.
type Project struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	Icon        *string `json:"icon"`
	Status      string  `json:"status"`
	Priority    string  `json:"priority"`
	StartDate   *string `json:"start_date"`
	DueDate     *string `json:"due_date"`
	Visibility  string  `json:"visibility"`
	WorkflowID  *string `json:"workflow_id"`
	LeadAgentID *string `json:"lead_agent_id"`
	// CheckinEnabled and CheckinIntervalSeconds are the Lead Agent's check-in.
	CheckinEnabled         *bool  `json:"checkin_enabled"`
	CheckinIntervalSeconds *int64 `json:"checkin_interval_seconds"`
}

// ProjectResource is one entry the CLI prints for `multica project resource
// list`.
type ProjectResource struct {
	ID           string          `json:"id"`
	ResourceType string          `json:"resource_type"`
	ResourceRef  json.RawMessage `json:"resource_ref"`
	Label        *string         `json:"label"`
	Position     int             `json:"position"`
}

// Squad is the JSON the CLI prints for `multica squad get`. AvatarURL is nil
// when the server has no avatar.
type Squad struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Instructions string  `json:"instructions"`
	HandoffMode  string  `json:"handoff_mode"`
	LeaderID     string  `json:"leader_id"`
	AvatarURL    *string `json:"avatar_url"`
}

// LabelGet runs `multica label get <id>`.
func (c *CLI) LabelGet(ctx context.Context, id string) (Label, error) {
	var label Label
	err := c.runJSON(ctx, &label, "label", "get", id, "--output", "json")
	return label, err
}

// LabelUpdate runs `multica label update <id>` with flags, such as
// "--description", "d".
func (c *CLI) LabelUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"label", "update", id}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// SkillLabelList runs `multica skill label list <skill-id>`.
func (c *CLI) SkillLabelList(ctx context.Context, skillID string) ([]Label, error) {
	var labels []Label
	err := c.runJSON(ctx, &labels, "skill", "label", "list", skillID, "--output", "json")
	return labels, err
}

// ProjectGet runs `multica project get <id>`.
func (c *CLI) ProjectGet(ctx context.Context, id string) (Project, error) {
	var project Project
	err := c.runJSON(ctx, &project, "project", "get", id, "--output", "json")
	return project, err
}

// ProjectUpdate runs `multica project update <id>` with flags, such as
// "--status", "in_progress".
func (c *CLI) ProjectUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"project", "update", id, "--output", "json"}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// ProjectResourceList runs `multica project resource list <project-id>`.
func (c *CLI) ProjectResourceList(ctx context.Context, projectID string) ([]ProjectResource, error) {
	var resources []ProjectResource
	err := c.runJSON(ctx, &resources, "project", "resource", "list", projectID, "--output", "json")
	return resources, err
}

// ProjectResourceGet finds the resource with the ID in `multica project
// resource list <project-id>`; the CLI has no command that reads one.
func (c *CLI) ProjectResourceGet(ctx context.Context, projectID, id string) (ProjectResource, error) {
	resources, err := c.ProjectResourceList(ctx, projectID)
	if err != nil {
		return ProjectResource{}, err
	}
	for _, resource := range resources {
		if resource.ID == id {
			return resource, nil
		}
	}
	return ProjectResource{}, fmt.Errorf("project resource %s: %w", id, ErrNotFound)
}

// ProjectResourceUpdate runs `multica project resource update <project-id>
// <id>` with flags, such as "--position", "3".
func (c *CLI) ProjectResourceUpdate(ctx context.Context, projectID, id string, flags ...string) error {
	args := append([]string{"project", "resource", "update", projectID, id, "--output", "json"}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// SquadGet runs `multica squad get <id>`.
func (c *CLI) SquadGet(ctx context.Context, id string) (Squad, error) {
	var squad Squad
	err := c.runJSON(ctx, &squad, "squad", "get", id, "--output", "json")
	return squad, err
}

// SquadUpdate runs `multica squad update <id>` with flags, such as
// "--handoff-mode", "direct".
func (c *CLI) SquadUpdate(ctx context.Context, id string, flags ...string) (Squad, error) {
	var squad Squad
	args := append([]string{"squad", "update", id, "--output", "json"}, flags...)
	err := c.runJSON(ctx, &squad, args...)
	return squad, err
}

// SquadMember is one entry the CLI prints for `multica squad member list`.
type SquadMember struct {
	MemberType string `json:"member_type"`
	MemberID   string `json:"member_id"`
	Role       string `json:"role"`
}

// SquadMemberGet finds the member with the ID in `multica squad member list
// <squad-id>`; the CLI has no command that reads one member.
func (c *CLI) SquadMemberGet(ctx context.Context, squadID, memberID string) (SquadMember, error) {
	var members []SquadMember
	if err := c.runJSON(ctx, &members, "squad", "member", "list", squadID, "--output", "json"); err != nil {
		return SquadMember{}, err
	}
	for _, member := range members {
		if member.MemberID == memberID {
			return member, nil
		}
	}
	return SquadMember{}, fmt.Errorf("member %s of squad %s: %w", memberID, squadID, ErrNotFound)
}

// SquadMemberSetRole runs `multica squad member set-role <squad-id>` for an
// agent member.
func (c *CLI) SquadMemberSetRole(ctx context.Context, squadID, agentID, role string) error {
	return c.runJSON(ctx, nil, "squad", "member", "set-role", squadID, "--member-id", agentID, "--role", role, "--output", "json")
}

// Agent is the JSON the CLI prints for `multica agent get`. AvatarURL is nil
// when the server has no avatar.
type Agent struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Instructions  string  `json:"instructions"`
	AvatarURL     *string `json:"avatar_url"`
	Model         string  `json:"model"`
	ThinkingLevel string  `json:"thinking_level"`
	// PermissionMode and InvocationTargets are who may invoke the agent.
	PermissionMode    string             `json:"permission_mode"`
	InvocationTargets []InvocationTarget `json:"invocation_targets"`
}

// InvocationTarget is one entry of an agent's allow-list. TargetID is nil for
// the whole workspace.
type InvocationTarget struct {
	TargetType string  `json:"target_type"`
	TargetID   *string `json:"target_id"`
}

// AgentGet runs `multica agent get <id>`.
func (c *CLI) AgentGet(ctx context.Context, id string) (Agent, error) {
	var agent Agent
	err := c.runJSON(ctx, &agent, "agent", "get", id, "--output", "json")
	return agent, err
}

// AgentUpdate runs `multica agent update <id>` with flags, such as
// "--model", "m".
func (c *CLI) AgentUpdate(ctx context.Context, id string, flags ...string) (Agent, error) {
	var agent Agent
	args := append([]string{"agent", "update", id, "--output", "json"}, flags...)
	err := c.runJSON(ctx, &agent, args...)
	return agent, err
}

// AgentAvatar runs `multica agent avatar <id> --file <file>`, which uploads
// file as the agent's picture.
func (c *CLI) AgentAvatar(ctx context.Context, id, file string) (Agent, error) {
	var agent Agent
	err := c.runJSON(ctx, &agent, "agent", "avatar", id, "--file", file, "--output", "json")
	return agent, err
}

// IssueView is the JSON the CLI prints for `multica view get`. ScopeID and
// ScopeVariant are nil when the server has no value.
type IssueView struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	ScopeType    string         `json:"scope_type"`
	ScopeID      *string        `json:"scope_id"`
	ScopeVariant *string        `json:"scope_variant"`
	Visibility   string         `json:"visibility"`
	Query        map[string]any `json:"query"`
	Display      map[string]any `json:"display"`
}

// IssueViewGet runs `multica view get <id>`.
func (c *CLI) IssueViewGet(ctx context.Context, id string) (IssueView, error) {
	var view IssueView
	err := c.runJSON(ctx, &view, "view", "get", id, "--output", "json")
	return view, err
}

// IssueViewUpdate runs `multica view update <id>` with flags, such as
// "--visibility", "private".
func (c *CLI) IssueViewUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"view", "update", id, "--output", "json"}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// QuickAction is the JSON the CLI prints for `multica quick-action get`.
type QuickAction struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	AssigneeType string `json:"assignee_type"`
	AssigneeID   string `json:"assignee_id"`
	Prompt       string `json:"prompt"`
	Visibility   string `json:"visibility"`
	Status       string `json:"status"`
}

// QuickActionGet runs `multica quick-action get <id>`, which finds archived
// actions too. That command exits 1, not 4, for a missing action, so its
// message is what marks ErrNotFound.
func (c *CLI) QuickActionGet(ctx context.Context, id string) (QuickAction, error) {
	var action QuickAction
	err := c.runJSON(ctx, &action, "quick-action", "get", id, "--output", "json")
	if err != nil && !errors.Is(err, ErrNotFound) && strings.Contains(err.Error(), fmt.Sprintf("quick action %q not found", id)) {
		err = fmt.Errorf("%w: %w", ErrNotFound, err)
	}
	return action, err
}

// QuickActionUpdate runs `multica quick-action update <id>` with flags, such
// as "--status", "archived".
func (c *CLI) QuickActionUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"quick-action", "update", id, "--output", "json"}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// MCPServer is one entry the CLI prints for `multica workspace mcp list`,
// which never shows the server's configuration, and for `multica agent mcp
// list`, which alone sets Enabled.
type MCPServer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Transport string `json:"transport"`
	Enabled   bool   `json:"enabled"`
}

// MCPServerGet finds the server with the ID in `multica workspace mcp list`;
// the CLI has no command that reads one server.
func (c *CLI) MCPServerGet(ctx context.Context, id string) (MCPServer, error) {
	return c.findMCPServer(ctx, id, "workspace", "mcp", "list")
}

// MCPServerUpdate runs `multica workspace mcp update <id>` with flags, such
// as "--name", "n".
func (c *CLI) MCPServerUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"workspace", "mcp", "update", id, "--output", "json"}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// AgentMCPServerGet finds the server with the ID in `multica agent mcp list
// <agent-id>`.
func (c *CLI) AgentMCPServerGet(ctx context.Context, agentID, serverID string) (MCPServer, error) {
	return c.findMCPServer(ctx, serverID, "agent", "mcp", "list", agentID)
}

// AgentMCPServerDisable runs `multica agent mcp disable <agent-id>
// <server-id>`.
func (c *CLI) AgentMCPServerDisable(ctx context.Context, agentID, serverID string) error {
	return c.runJSON(ctx, nil, "agent", "mcp", "disable", agentID, serverID, "--output", "json")
}

// findMCPServer finds the server with the ID in what the list command prints.
func (c *CLI) findMCPServer(ctx context.Context, id string, list ...string) (MCPServer, error) {
	var servers []MCPServer
	if err := c.runJSON(ctx, &servers, append(list, "--output", "json")...); err != nil {
		return MCPServer{}, err
	}
	for _, server := range servers {
		if server.ID == id {
			return server, nil
		}
	}
	return MCPServer{}, fmt.Errorf("MCP server %s: %w", id, ErrNotFound)
}

// runJSON runs the CLI with args and decodes its stdout into out, unless out
// is nil. A failure
// names the command and carries the CLI's stderr, so a test log shows what
// was run and what the CLI said.
func (c *CLI) runJSON(ctx context.Context, out any, args ...string) error {
	cmd := exec.CommandContext(ctx, c.Path, args...)
	// Run from Home too: the CLI refuses writes from inside a Multica agent's
	// working directory, where this suite may run.
	cmd.Dir = c.Home
	cmd.Env = []string{
		"HOME=" + c.Home,
		"MULTICA_SERVER_URL=" + c.ServerURL,
		"MULTICA_TOKEN=" + c.Token,
		"MULTICA_WORKSPACE_ID=" + c.WorkspaceID,
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	command := "multica " + strings.Join(args, " ")
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == exitCodeNotFound {
			err = ErrNotFound
		}
		return fmt.Errorf("%s: %w; stderr: %s", command, err, strings.TrimSpace(stderr.String()))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(stdout.Bytes(), out); err != nil {
		return fmt.Errorf("%s: decoding output: %w; stderr: %s", command, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// Autopilot is the autopilot in the JSON the CLI prints for
// `multica autopilot get`.
type Autopilot struct {
	ID                 string  `json:"id"`
	Title              string  `json:"title"`
	Description        *string `json:"description"`
	ProjectID          *string `json:"project_id"`
	Status             string  `json:"status"`
	ExecutionMode      string  `json:"execution_mode"`
	IssueTitleTemplate *string `json:"issue_title_template"`
}

// AutopilotGet runs `multica autopilot get <id>`.
func (c *CLI) AutopilotGet(ctx context.Context, id string) (Autopilot, error) {
	var out struct {
		Autopilot Autopilot `json:"autopilot"`
	}
	err := c.runJSON(ctx, &out, "autopilot", "get", id, "--output", "json")
	return out.Autopilot, err
}

// AutopilotUpdate runs `multica autopilot update <id>` with flags, such as
// "--status", "paused".
func (c *CLI) AutopilotUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"autopilot", "update", id, "--output", "json"}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// AutopilotTrigger is one trigger in the JSON the CLI prints for
// `multica autopilot trigger-list`. The CLI redacts the webhook token.
type AutopilotTrigger struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"`
	Enabled        bool    `json:"enabled"`
	CronExpression *string `json:"cron_expression"`
	Timezone       *string `json:"timezone"`
	Label          *string `json:"label"`
	Provider       *string `json:"provider"`
	// SigningSecretHint is the last 4 characters of the signing secret, or
	// nil when none is set.
	SigningSecretHint *string `json:"signing_secret_hint"`
}

// AutopilotTriggerList runs `multica autopilot trigger-list <autopilot-id>`.
func (c *CLI) AutopilotTriggerList(ctx context.Context, autopilotID string) ([]AutopilotTrigger, error) {
	var out struct {
		Triggers []AutopilotTrigger `json:"triggers"`
	}
	err := c.runJSON(ctx, &out, "autopilot", "trigger-list", autopilotID, "--output", "json")
	return out.Triggers, err
}

// AutopilotTriggerGet finds the trigger with the ID in
// `multica autopilot trigger-list <autopilot-id>`, which is the only way the
// CLI reads a trigger.
func (c *CLI) AutopilotTriggerGet(ctx context.Context, autopilotID, id string) (AutopilotTrigger, error) {
	triggers, err := c.AutopilotTriggerList(ctx, autopilotID)
	if err != nil {
		return AutopilotTrigger{}, err
	}
	for _, trigger := range triggers {
		if trigger.ID == id {
			return trigger, nil
		}
	}
	return AutopilotTrigger{}, fmt.Errorf("autopilot trigger %s: %w", id, ErrNotFound)
}

// AutopilotTriggerUpdate runs `multica autopilot trigger-update
// <autopilot-id> <id>` with flags, such as "--label", "l".
func (c *CLI) AutopilotTriggerUpdate(ctx context.Context, autopilotID, id string, flags ...string) error {
	args := append([]string{"autopilot", "trigger-update", autopilotID, id, "--output", "json"}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// AgentEnvGet runs `multica agent env get <id> --show-values`, which prints
// the agent's environment variables.
func (c *CLI) AgentEnvGet(ctx context.Context, id string) (map[string]string, error) {
	var out struct {
		CustomEnv map[string]string `json:"custom_env"`
	}
	err := c.runJSON(ctx, &out, "agent", "env", "get", id, "--show-values", "--output", "json")
	return out.CustomEnv, err
}

// AgentEnvSet runs `multica agent env set <id> --custom-env <json>`, which
// replaces every environment variable of the agent with env.
func (c *CLI) AgentEnvSet(ctx context.Context, id string, env map[string]string) error {
	encoded, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return c.runJSON(ctx, nil, "agent", "env", "set", id, "--custom-env", string(encoded))
}

// Workflow is the JSON the CLI prints for `multica workflow get`.
type Workflow struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Steps       []WorkflowStep `json:"steps"`
}

// WorkflowStep is one step of a Workflow.
type WorkflowStep struct {
	StatusKey string `json:"status_key"`
	Handler   struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"handler"`
	Instructions  string `json:"instructions"`
	NextStatusKey string `json:"next_status_key"`
}

// WorkflowGet runs `multica workflow get <id>`.
func (c *CLI) WorkflowGet(ctx context.Context, id string) (Workflow, error) {
	var workflow Workflow
	err := c.runJSON(ctx, &workflow, "workflow", "get", id, "--output", "json")
	return workflow, err
}

// WorkflowUpdate runs `multica workflow update <id>` with flags, such as
// "--description", "d".
func (c *CLI) WorkflowUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"workflow", "update", id, "--output", "json"}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// Issue is the JSON the CLI prints for `multica issue get`, reduced to what
// the suite checks.
type Issue struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// IssueCreate runs `multica issue create` for an issue of the project on
// the status.
func (c *CLI) IssueCreate(ctx context.Context, title, projectID, status string) (Issue, error) {
	var issue Issue
	err := c.runJSON(ctx, &issue, "issue", "create", "--title", title, "--project", projectID, "--status", status, "--output", "json")
	return issue, err
}

// IssueGet runs `multica issue get <id>`.
func (c *CLI) IssueGet(ctx context.Context, id string) (Issue, error) {
	var issue Issue
	err := c.runJSON(ctx, &issue, "issue", "get", id, "--output", "json")
	return issue, err
}

// WorkspaceMember is one entry the CLI prints for `multica workspace member
// list`. The CLI does not list guests.
type WorkspaceMember struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

// WorkspaceMemberList runs `multica workspace member list`.
func (c *CLI) WorkspaceMemberList(ctx context.Context) ([]WorkspaceMember, error) {
	var members []WorkspaceMember
	err := c.runJSON(ctx, &members, "workspace", "member", "list", "--output", "json")
	return members, err
}

// IssueStatus is the JSON the CLI prints for `multica issue-status get`.
// Optional fields are nil when the server has no value.
type IssueStatus struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Color       *string `json:"color"`
	Icon        *string `json:"icon"`
}

// IssueStatusGet runs `multica issue-status get <id>`.
func (c *CLI) IssueStatusGet(ctx context.Context, id string) (IssueStatus, error) {
	var status IssueStatus
	err := c.runJSON(ctx, &status, "issue-status", "get", id, "--output", "json")
	return status, err
}

// IssueStatusUpdate runs `multica issue-status update <id>` with flags, such
// as "--color", "#ef4444".
func (c *CLI) IssueStatusUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"issue-status", "update", id}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// Property is the JSON the CLI prints for `multica property get`. Optional
// fields are nil when the server has no value.
type Property struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Icon        *string `json:"icon"`
}

// PropertyGet runs `multica property get <id>`.
func (c *CLI) PropertyGet(ctx context.Context, id string) (Property, error) {
	var property Property
	err := c.runJSON(ctx, &property, "property", "get", id, "--output", "json")
	return property, err
}

// PropertyUpdate runs `multica property update <id>` with flags, such as
// "--icon", "flag".
func (c *CLI) PropertyUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"property", "update", id}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// Skill is the JSON the CLI prints for `multica skill get`. Description is
// nil when the server has no value.
type Skill struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

// SkillGet runs `multica skill get <id>`.
func (c *CLI) SkillGet(ctx context.Context, id string) (Skill, error) {
	var skill Skill
	err := c.runJSON(ctx, &skill, "skill", "get", id, "--output", "json")
	return skill, err
}

// SkillUpdate runs `multica skill update <id>` with flags, such as
// "--description", "d".
func (c *CLI) SkillUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"skill", "update", id}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// RuntimeProfile is one entry the CLI prints for `multica runtime profile
// list`. Description is nil when the server has no value.
type RuntimeProfile struct {
	ID          string  `json:"id"`
	DisplayName string  `json:"display_name"`
	Description *string `json:"description"`
	Enabled     bool    `json:"enabled"`
}

// RuntimeProfileGet finds the profile with the ID in `multica runtime
// profile list`; the CLI has no command that reads one profile.
func (c *CLI) RuntimeProfileGet(ctx context.Context, id string) (RuntimeProfile, error) {
	var profiles []RuntimeProfile
	if err := c.runJSON(ctx, &profiles, "runtime", "profile", "list", "--output", "json"); err != nil {
		return RuntimeProfile{}, err
	}
	for _, profile := range profiles {
		if profile.ID == id {
			return profile, nil
		}
	}
	return RuntimeProfile{}, fmt.Errorf("runtime profile %s: %w", id, ErrNotFound)
}

// RuntimeProfileUpdate runs `multica runtime profile update <id>` with
// flags, such as "--description", "d".
func (c *CLI) RuntimeProfileUpdate(ctx context.Context, id string, flags ...string) error {
	args := append([]string{"runtime", "profile", "update", id}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// Repo is one entry the CLI prints for `multica repo list`. Description is
// nil when the server has no value.
type Repo struct {
	URL         string  `json:"url"`
	Description *string `json:"description"`
}

// RepoGet finds the repository with the URL in `multica repo list`; the CLI
// has no command that reads one repository.
func (c *CLI) RepoGet(ctx context.Context, url string) (Repo, error) {
	var repos []Repo
	if err := c.runJSON(ctx, &repos, "repo", "list", "--output", "json"); err != nil {
		return Repo{}, err
	}
	for _, repo := range repos {
		if repo.URL == url {
			return repo, nil
		}
	}
	return Repo{}, fmt.Errorf("repository %s: %w", url, ErrNotFound)
}

// RepoAdd runs `multica repo add <url>` with flags, such as
// "--description", "d".
func (c *CLI) RepoAdd(ctx context.Context, url string, flags ...string) error {
	args := append([]string{"repo", "add", url, "--output", "json"}, flags...)
	return c.runJSON(ctx, nil, args...)
}

// RepoRemove runs `multica repo remove <url>`.
func (c *CLI) RepoRemove(ctx context.Context, url string) error {
	return c.runJSON(ctx, nil, "repo", "remove", url, "--output", "json")
}

// KnowledgeBaseEntry is a doc or a folder in the JSON the CLI prints for
// `multica doc list`. FolderID is the folder a doc is in and ParentID the
// folder a folder is in; each is nil at the top level and for the other
// kind.
type KnowledgeBaseEntry struct {
	ID       string  `json:"id"`
	FolderID *string `json:"folder_id"`
	ParentID *string `json:"parent_id"`
}

// KnowledgeBaseEntryGet finds the doc or folder with the ID in
// `multica doc list`, which lists both.
func (c *CLI) KnowledgeBaseEntryGet(ctx context.Context, id string) (KnowledgeBaseEntry, error) {
	var list struct {
		Docs    []KnowledgeBaseEntry `json:"docs"`
		Folders []KnowledgeBaseEntry `json:"folders"`
	}
	if err := c.runJSON(ctx, &list, "doc", "list", "--output", "json"); err != nil {
		return KnowledgeBaseEntry{}, err
	}
	for _, entry := range append(list.Docs, list.Folders...) {
		if entry.ID == id {
			return entry, nil
		}
	}
	return KnowledgeBaseEntry{}, fmt.Errorf("doc or folder %s: %w", id, ErrNotFound)
}

// DocMove runs `multica doc move <id> --folder <folder-id>`.
func (c *CLI) DocMove(ctx context.Context, id, folderID string) error {
	return c.runJSON(ctx, nil, "doc", "move", id, "--folder", folderID, "--output", "json")
}

// DocFolderMove runs `multica doc folder move <id> --parent <parent-id>`.
func (c *CLI) DocFolderMove(ctx context.Context, id, parentID string) error {
	return c.runJSON(ctx, nil, "doc", "folder", "move", id, "--parent", parentID, "--output", "json")
}
