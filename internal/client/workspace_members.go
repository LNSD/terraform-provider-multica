package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// guestsCapability is the client capability that makes the member and
// invitation lists include guests. The server hides guests from clients
// that do not declare it, because older web clients cannot show them.
//
//upstream:func clientRendersGuestRole
const guestsCapability = "workspace-guests-v1"

// Role is a member's role in the workspace.
type Role string

const (
	// RoleOwner may do everything, including manage other owners.
	RoleOwner Role = "owner"
	// RoleAdmin manages the workspace and its members, except owners.
	RoleAdmin Role = "admin"
	// RoleMember works in the workspace.
	RoleMember Role = "member"
	// RoleGuest sees only the projects it is given.
	RoleGuest Role = "guest"
)

// Member is a member of a workspace, with the user's name and email.
//
// Only the fields the provider needs are decoded.
//
//upstream:type MemberWithUserResponse
type Member struct {
	// ID is the UUID of the membership row.
	ID MembershipID `json:"id"`
	// UserID is the UUID of the user. Other objects (a project lead, a squad
	// member, an invocation target) refer to the member by this.
	UserID MemberID `json:"user_id"`
	// Role is the member's role.
	Role Role `json:"role"`
	// Name is the user's display name.
	Name string `json:"name"`
	// Email is the user's email address.
	Email string `json:"email"`
	// ProjectIDs are a guest's projects that the token's user can see
	// itself. Empty for other roles, and never sent by
	// ListWithoutGuests, which leaves guests out.
	ProjectIDs []ProjectID `json:"project_ids"`
}

// Invitation is a pending invitation to join the workspace.
//
// Only the fields the provider needs are decoded.
//
//upstream:type InvitationResponse
type Invitation struct {
	// ID is the invitation's UUID.
	ID InvitationID `json:"id"`
	// InviteeEmail is lower case.
	InviteeEmail string `json:"invitee_email"`
	// Role is the role the invitee gets on accepting; never RoleOwner.
	Role Role `json:"role"`
	// ProjectIDs are a guest invitee's projects that the token's user can
	// see itself. Empty for other roles.
	ProjectIDs []ProjectID `json:"project_ids"`
}

// CreateInvitationRequest is the body of POST /api/workspaces/{id}/members.
//
//upstream:type CreateMemberRequest
type CreateInvitationRequest struct {
	// Email is trimmed and lower-cased by the server.
	Email string `json:"email"`
	// Role must not be RoleOwner.
	Role Role `json:"role"`
	// ProjectIDs are required for a guest and ignored otherwise.
	ProjectIDs []ProjectID `json:"project_ids,omitempty"`
}

// UpdateMemberRoleRequest is the body of PATCH
// /api/workspaces/{id}/members/{memberId}.
//
//upstream:type UpdateMemberRequest
type UpdateMemberRoleRequest struct {
	Role Role `json:"role"`
	// ProjectIDs are required when the member becomes a guest and must be nil
	// otherwise.
	ProjectIDs []ProjectID `json:"project_ids,omitempty"`
}

// setMemberProjectsJSON is the body of PUT
// /api/workspaces/{id}/members/{memberId}/projects.
//
//upstream:type SetMemberProjectsRequest
type setMemberProjectsJSON struct {
	ProjectIDs []ProjectID `json:"project_ids"`
}

// WorkspaceMembersService is the endpoints that invite people to the
// client's workspace and manage its members. Every write needs a human's
// token with the owner or admin role; a personal access token is one.
type WorkspaceMembersService struct {
	client *Client
}

func workspaceMembersPath(workspaceID WorkspaceID) string {
	return workspacePath(workspaceID) + "/members"
}

func workspaceMemberPath(workspaceID WorkspaceID, id MembershipID) string {
	return workspaceMembersPath(workspaceID) + "/" + url.PathEscape(string(id))
}

func workspaceInvitationsPath(workspaceID WorkspaceID) string {
	return workspacePath(workspaceID) + "/invitations"
}

func workspaceInvitationPath(workspaceID WorkspaceID, id InvitationID) string {
	return workspaceInvitationsPath(workspaceID) + "/" + url.PathEscape(string(id))
}

// List returns every member of the workspace, guests included: it declares
// the client capability that makes Multica return them.
//
// GET /api/workspaces/{id}/members
//
//upstream:handler ListMembersWithUser
func (s *WorkspaceMembersService) List(ctx context.Context) ([]Member, error) {
	var members []Member
	request := rawRequest{method: http.MethodGet, path: workspaceMembersPath(s.client.workspaceID), clientCapabilities: guestsCapability}
	if err := s.client.send(ctx, request, &members); err != nil {
		return nil, fmt.Errorf("list members of workspace %q: %w", s.client.workspaceID, err)
	}
	return members, nil
}

// ListWithoutGuests returns the members of the workspace, guests left out.
// It is List without the client capability: the server leaves out guests
// unless the request declares it, and the multica_workspace_member(s) data sources
// have always read the workspace without them.
//
// GET /api/workspaces/{id}/members
//
//upstream:handler ListMembersWithUser
func (s *WorkspaceMembersService) ListWithoutGuests(ctx context.Context) ([]Member, error) {
	var members []Member
	request := rawRequest{method: http.MethodGet, path: workspaceMembersPath(s.client.workspaceID)}
	if err := s.client.send(ctx, request, &members); err != nil {
		return nil, fmt.Errorf("list members of workspace %q: %w", s.client.workspaceID, err)
	}
	return members, nil
}

// ListInvitations returns the workspace's pending invitations that have not
// expired, guest invitations included.
//
// GET /api/workspaces/{id}/invitations
//
//upstream:handler ListWorkspaceInvitations
func (s *WorkspaceMembersService) ListInvitations(ctx context.Context) ([]Invitation, error) {
	var invitations []Invitation
	request := rawRequest{method: http.MethodGet, path: workspaceInvitationsPath(s.client.workspaceID), clientCapabilities: guestsCapability}
	if err := s.client.send(ctx, request, &invitations); err != nil {
		return nil, fmt.Errorf("list invitations of workspace %q: %w", s.client.workspaceID, err)
	}
	return invitations, nil
}

// Invite creates an invitation, which Multica emails to the person. It
// expires after 7 days. The server refuses a person who is already a member
// or already has a pending invitation (409), and limits how many
// invitations are sent (429).
//
// POST /api/workspaces/{id}/members
//
//upstream:handler CreateInvitation
func (s *WorkspaceMembersService) Invite(ctx context.Context, request CreateInvitationRequest) (*Invitation, error) {
	var invitation Invitation
	if err := s.client.do(ctx, http.MethodPost, workspaceMembersPath(s.client.workspaceID), request, &invitation); err != nil {
		return nil, fmt.Errorf("invite %q to workspace %q: %w", request.Email, s.client.workspaceID, err)
	}
	return &invitation, nil
}

// RevokeInvitation cancels a pending invitation. An invitation that is no
// longer pending is a 404.
//
// DELETE /api/workspaces/{id}/invitations/{invitationId}
//
//upstream:handler RevokeInvitation
func (s *WorkspaceMembersService) RevokeInvitation(ctx context.Context, id InvitationID) error {
	path := workspaceInvitationPath(s.client.workspaceID, id)
	if err := s.client.do(ctx, http.MethodDelete, path, nil, nil); err != nil {
		return fmt.Errorf("revoke invitation %q: %w", id, err)
	}
	return nil
}

// UpdateRole changes a member's role and returns the member. Only an owner
// may make someone an owner or change an owner's role.
//
// Becoming a guest revokes like Remove does: Multica disables the member's
// runtimes, archives the agents on them and cancels their tasks.
//
// PATCH /api/workspaces/{id}/members/{memberId}
//
//upstream:handler UpdateMember
func (s *WorkspaceMembersService) UpdateRole(ctx context.Context, id MembershipID, request UpdateMemberRoleRequest) (*Member, error) {
	var member Member
	if err := s.client.do(ctx, http.MethodPatch, workspaceMemberPath(s.client.workspaceID, id), request, &member); err != nil {
		return nil, fmt.Errorf("update role of member %q: %w", id, err)
	}
	return &member, nil
}

// SetProjects replaces the projects of a member who is a guest.
//
// PUT /api/workspaces/{id}/members/{memberId}/projects
//
//upstream:handler SetMemberProjects
func (s *WorkspaceMembersService) SetProjects(ctx context.Context, id MembershipID, projectIDs []ProjectID) (*Member, error) {
	var member Member
	path := workspaceMemberPath(s.client.workspaceID, id) + "/projects"
	body := setMemberProjectsJSON{ProjectIDs: projectIDs}
	if body.ProjectIDs == nil {
		// A null project_ids would not be a list; send [] for no projects.
		body.ProjectIDs = []ProjectID{}
	}
	if err := s.client.do(ctx, http.MethodPut, path, body, &member); err != nil {
		return nil, fmt.Errorf("set projects of member %q: %w", id, err)
	}
	return &member, nil
}

// Remove removes a member from the workspace. Multica also disables the
// runtimes they own, archives the agents on those runtimes and cancels
// their tasks. It refuses to remove the last owner.
//
// DELETE /api/workspaces/{id}/members/{memberId}
//
//upstream:handler DeleteMember
func (s *WorkspaceMembersService) Remove(ctx context.Context, id MembershipID) error {
	if err := s.client.do(ctx, http.MethodDelete, workspaceMemberPath(s.client.workspaceID, id), nil, nil); err != nil {
		return fmt.Errorf("remove member %q: %w", id, err)
	}
	return nil
}
