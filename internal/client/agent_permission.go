package client

import (
	"encoding/json"
	"errors"
	"fmt"
)

// PermissionMode says who may invoke an agent.
//
// Upstream: the permission_mode values in server/internal/handler/agent_permission.go.
type PermissionMode string

const (
	// PermissionModePrivate: only the agent's owner may invoke it.
	PermissionModePrivate PermissionMode = "private"
	// PermissionModePublicTo: the members and teams in the agent's
	// invocation targets may invoke it.
	PermissionModePublicTo PermissionMode = "public_to"
)

// InvocationTargetType is the kind of an InvocationTarget.
type InvocationTargetType string

const (
	// InvocationTargetWorkspace: every member of the workspace. Has no ID.
	InvocationTargetWorkspace InvocationTargetType = "workspace"
	// InvocationTargetMember: one member. Has a member ID.
	InvocationTargetMember InvocationTargetType = "member"
	// InvocationTargetTeam: every member of one team. Has a team ID.
	InvocationTargetTeam InvocationTargetType = "team"
)

// InvocationTarget is one entry in a "public_to" agent's allow-list.
//
// The fields are private so a target can only be built with
// WorkspaceTarget, MemberTarget or TeamTarget: a workspace target never has
// an ID, and a member or team target always has one.
type InvocationTarget struct {
	targetType InvocationTargetType
	// targetID is "" for a workspace target.
	targetID string
}

// WorkspaceTarget allows every member of the workspace.
func WorkspaceTarget() InvocationTarget {
	return InvocationTarget{targetType: InvocationTargetWorkspace}
}

// MemberTarget allows one member.
func MemberTarget(id MemberID) InvocationTarget {
	return InvocationTarget{targetType: InvocationTargetMember, targetID: string(id)}
}

// TeamTarget allows every member of one team.
func TeamTarget(id TeamID) InvocationTarget {
	return InvocationTarget{targetType: InvocationTargetTeam, targetID: string(id)}
}

// Type returns the kind of target.
func (t InvocationTarget) Type() InvocationTargetType {
	return t.targetType
}

// ID returns the member or team ID, or "" for a workspace target.
func (t InvocationTarget) ID() string {
	return t.targetID
}

// invocationTargetJSON is the wire shape of an InvocationTarget.
//
//upstream:type AgentInvocationTargetDTO
type invocationTargetJSON struct {
	TargetType InvocationTargetType `json:"target_type"`
	// TargetID is null for a workspace target.
	TargetID *string `json:"target_id"`
}

// MarshalJSON writes the wire shape.
func (t InvocationTarget) MarshalJSON() ([]byte, error) {
	wire := invocationTargetJSON{TargetType: t.targetType}
	if t.targetID != "" {
		wire.TargetID = &t.targetID
	}
	return json.Marshal(wire)
}

// UnmarshalJSON reads the wire shape as the server sent it, without
// validation, so a target type added by a newer server still decodes.
func (t *InvocationTarget) UnmarshalJSON(data []byte) error {
	var wire invocationTargetJSON
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode invocation target: %w", err)
	}
	t.targetType = wire.TargetType
	t.targetID = ""
	if wire.TargetID != nil {
		t.targetID = *wire.TargetID
	}
	return nil
}

// Permission is who may invoke an agent, as sent in a create or update
// request: a mode and, for "public_to", a non-empty allow-list.
//
// The fields are private so a Permission can only be built with
// PrivatePermission or PublicPermission. A private permission with targets,
// or a public one without any, cannot be expressed. The zero value,
// Permission{}, is refused: a request carrying it fails with
// ErrZeroPermission.
type Permission struct {
	mode    PermissionMode
	targets []InvocationTarget
}

// PrivatePermission lets only the agent's owner invoke it.
func PrivatePermission() Permission {
	return Permission{mode: PermissionModePrivate}
}

// PublicPermission lets the given members, teams or the whole workspace
// invoke the agent. At least one target is required.
func PublicPermission(first InvocationTarget, more ...InvocationTarget) Permission {
	targets := append([]InvocationTarget{first}, more...)
	return Permission{mode: PermissionModePublicTo, targets: targets}
}

// Mode returns the permission mode.
func (p Permission) Mode() PermissionMode {
	return p.mode
}

// Targets returns the allow-list. It is empty for a private permission.
func (p Permission) Targets() []InvocationTarget {
	return p.targets
}

// permissionJSON is the wire shape of a Permission inside a create or update
// request body: two sibling fields.
//
//upstream:type CreateAgentRequest
//upstream:type UpdateAgentRequest
type permissionJSON struct {
	PermissionMode    PermissionMode     `json:"permission_mode,omitempty"`
	InvocationTargets []InvocationTarget `json:"invocation_targets,omitempty"`
}

// permissionFields returns the wire fields for an optional Permission. A nil
// permission sends neither field.
func permissionFields(permission *Permission) permissionJSON {
	if permission == nil {
		return permissionJSON{}
	}
	return permissionJSON{PermissionMode: permission.mode, InvocationTargets: permission.targets}
}

// ErrZeroPermission is returned for a request carrying a Permission{}
// literal, the one way to get a Permission without a constructor.
var ErrZeroPermission = errors.New("multica client: permission must be built with PrivatePermission or PublicPermission")

func validatePermission(permission *Permission) error {
	if permission != nil && permission.mode == "" {
		return ErrZeroPermission
	}
	return nil
}
