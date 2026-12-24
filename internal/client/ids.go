package client

import "strings"

// Typed IDs. Every Multica object is identified by a UUID string, and giving
// each kind its own type makes passing, say, a runtime ID where an agent ID
// is expected a compile error instead of a 404 at run time.

// WorkspaceID identifies a workspace.
type WorkspaceID string

// AgentID identifies an agent.
type AgentID string

// RuntimeID identifies an agent runtime.
type RuntimeID string

// SkillID identifies a skill.
type SkillID string

// MemberID identifies a workspace member (a user).
type MemberID string

// MembershipID identifies one user's membership row in a workspace. Other
// objects refer to a member by MemberID (the user), not by this.
type MembershipID string

// InvitationID identifies an invitation to join a workspace.
type InvitationID string

// TeamID identifies a team of members.
type TeamID string

// ProjectID identifies a project.
type ProjectID string

// LabelID identifies a label.
type LabelID string

// FileID identifies an uploaded file (an attachment).
type FileID string

// SquadID identifies a squad.
type SquadID string

// AutopilotID identifies an autopilot.
type AutopilotID string

// PropertyID identifies a custom issue property definition.
type PropertyID string

// PropertyOptionID identifies one option of a select or multi_select
// property.
type PropertyOptionID string

// IssueStatusID identifies an issue status in the workspace catalog.
type IssueStatusID string

// RuntimeProfileID identifies a custom runtime profile.
type RuntimeProfileID string

// DaemonID identifies a machine running a Multica daemon. It is chosen by the
// daemon, not a UUID.
type DaemonID string

// DocID identifies a knowledge-base doc.
type DocID string

// DocFolderID identifies a knowledge-base folder.
type DocFolderID string

// MCPServerID identifies an MCP server in the workspace library.
type MCPServerID string

// IssueViewID identifies a saved issue view.
type IssueViewID string

// QuickActionID identifies an issue quick action.
type QuickActionID string

// ProjectResourceID identifies a resource attached to a project, such as a
// repository.
type ProjectResourceID string

// AutopilotTriggerID identifies a trigger of an autopilot.
type AutopilotTriggerID string

// IssueWorkflowID identifies an issue workflow.
type IssueWorkflowID string

// sameID reports whether a and b name the same object. The server accepts an
// upper-case UUID and returns lower case, so IDs match ignoring case.
func sameID[ID ~string](a, b ID) bool {
	return strings.EqualFold(string(a), string(b))
}
