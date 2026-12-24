package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/hashicorp/go-version"
)

// SquadHandoffModeSince is the release that added Squad.HandoffMode.
var SquadHandoffModeSince = version.Must(version.NewVersion("v0.13.0"))

// SquadHandoffMode is how the members of a squad pass an issue to each
// other.
type SquadHandoffMode string

const (
	// SquadHandoffLeader routes every handoff through the squad leader.
	SquadHandoffLeader SquadHandoffMode = "leader"
	// SquadHandoffDirect lets members hand an issue to each other directly.
	SquadHandoffDirect SquadHandoffMode = "direct"
)

// SquadMemberType says what a squad member's ID names.
type SquadMemberType string

const (
	// SquadMemberAgent is an agent; its ID is an AgentID.
	SquadMemberAgent SquadMemberType = "agent"
	// SquadMemberHuman is a workspace member; its ID is a MemberID.
	SquadMemberHuman SquadMemberType = "member"
)

// Squad is a squad, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type SquadResponse
type Squad struct {
	// ID is the squad's UUID.
	ID SquadID `json:"id"`
	// Name is the squad's display name.
	Name string `json:"name"`
	// Description is free text; empty when unset.
	Description string `json:"description"`
	// Instructions are given to the squad's agents; empty when unset.
	Instructions string `json:"instructions"`
	// HandoffMode is how members pass an issue to each other.
	//
	//upstream:since v0.13.0
	HandoffMode SquadHandoffMode `json:"handoff_mode"`
	// LeaderID is the agent that leads the squad. The leader is always a
	// member too.
	LeaderID AgentID `json:"leader_id"`
	// AvatarURL is the squad's picture, or nil (or "") for the default
	// avatar. An upload in private storage comes back as a signed URL (see
	// IsServedAvatarURLFor).
	AvatarURL *string `json:"avatar_url"`
	// ArchivedAt is when the squad was deleted, or nil. Deleting a squad
	// archives it, and an archived squad can still be read.
	ArchivedAt *time.Time `json:"archived_at"`
}

// SquadMember is one member of a squad.
//
//upstream:type SquadMemberResponse
type SquadMember struct {
	// SquadMemberKey names the member. Its fields stay flat in the JSON.
	SquadMemberKey
	// Role is free text describing the member's part in the squad. The
	// leader added by the server has the role "leader".
	Role string `json:"role"`
}

// SquadMemberKey names a member within a squad: what the member is and its
// ID. A member's role is not part of its identity. It is also the body of
// DELETE /api/squads/{id}/members.
//
//upstream:type SquadMemberResponse
type SquadMemberKey struct {
	// MemberType says what MemberID names.
	MemberType SquadMemberType `json:"member_type"`
	// MemberID is the UUID of the agent or workspace member.
	MemberID string `json:"member_id"`
}

// CreateSquadRequest is the body of POST /api/squads. The upstream handler
// decodes it into an anonymous struct, so it has no //upstream:type.
type CreateSquadRequest struct {
	// Name is required.
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// LeaderID is required. The server adds the leader as a member with
	// the role "leader".
	LeaderID  AgentID `json:"leader_id"`
	AvatarURL *string `json:"avatar_url,omitempty"`
}

// UpdateSquadRequest is the body of PUT /api/squads/{id}. A nil field is
// left unchanged. The upstream handler decodes it into an anonymous struct.
//
// Setting a new LeaderID adds that agent as a member if it is not one; the
// previous leader stays a member.
type UpdateSquadRequest struct {
	Name         *string           `json:"name,omitempty"`
	Description  *string           `json:"description,omitempty"`
	Instructions *string           `json:"instructions,omitempty"`
	HandoffMode  *SquadHandoffMode `json:"handoff_mode,omitempty"`
	LeaderID     *AgentID          `json:"leader_id,omitempty"`
	// AvatarURL "" clears the avatar.
	AvatarURL *string `json:"avatar_url,omitempty"`
}

// SquadsService is the /api/squads endpoints. Reach it as Client.Squads.
type SquadsService struct {
	client *Client
}

func squadPath(id SquadID) string {
	return "/api/squads/" + url.PathEscape(string(id))
}

func squadMembersPath(squadID SquadID) string {
	return squadPath(squadID) + "/members"
}

// List returns the workspace's squads, archived squads excluded.
//
// The response is a JSON array.
//
// GET /api/squads
//
//upstream:handler ListSquads
func (s *SquadsService) List(ctx context.Context) ([]Squad, error) {
	var squads []Squad
	if err := s.client.do(ctx, http.MethodGet, "/api/squads", nil, &squads); err != nil {
		return nil, fmt.Errorf("list squads: %w", err)
	}
	return squads, nil
}

// Get returns one squad by UUID, archived or not. An unknown ID is a 404
// (IsNotFound).
//
// GET /api/squads/{id}
//
//upstream:handler GetSquad
func (s *SquadsService) Get(ctx context.Context, id SquadID) (*Squad, error) {
	var squad Squad
	if err := s.client.do(ctx, http.MethodGet, squadPath(id), nil, &squad); err != nil {
		return nil, fmt.Errorf("get squad %q: %w", id, err)
	}
	return &squad, nil
}

// Create creates a squad and returns it.
//
// POST /api/squads
//
//upstream:handler CreateSquad
func (s *SquadsService) Create(ctx context.Context, request CreateSquadRequest) (*Squad, error) {
	var squad Squad
	if err := s.client.do(ctx, http.MethodPost, "/api/squads", request, &squad); err != nil {
		return nil, fmt.Errorf("create squad %q: %w", request.Name, err)
	}
	return &squad, nil
}

// Update changes the fields set in request and returns the squad.
//
// PUT /api/squads/{id}
//
//upstream:handler UpdateSquad
func (s *SquadsService) Update(ctx context.Context, id SquadID, request UpdateSquadRequest) (*Squad, error) {
	var squad Squad
	if err := s.client.do(ctx, http.MethodPut, squadPath(id), request, &squad); err != nil {
		return nil, fmt.Errorf("update squad %q: %w", id, err)
	}
	return &squad, nil
}

// Delete archives a squad. Its issues, autopilots and workflow steps pass to
// the leader. Deleting an archived squad is an error. An unknown ID is a 404
// (IsNotFound).
//
// DELETE /api/squads/{id}
//
//upstream:handler DeleteSquad
func (s *SquadsService) Delete(ctx context.Context, id SquadID) error {
	if err := s.client.do(ctx, http.MethodDelete, squadPath(id), nil, nil); err != nil {
		return fmt.Errorf("delete squad %q: %w", id, err)
	}
	return nil
}

// ListMembers returns every member of a squad, the leader included.
//
// GET /api/squads/{id}/members
//
//upstream:handler ListSquadMembers
func (s *SquadsService) ListMembers(ctx context.Context, squadID SquadID) ([]SquadMember, error) {
	var members []SquadMember
	if err := s.client.do(ctx, http.MethodGet, squadMembersPath(squadID), nil, &members); err != nil {
		return nil, fmt.Errorf("list members of squad %q: %w", squadID, err)
	}
	return members, nil
}

// AddMember adds a member to a squad. Adding one already there is a 409.
//
// POST /api/squads/{id}/members
//
//upstream:handler AddSquadMember
func (s *SquadsService) AddMember(ctx context.Context, squadID SquadID, member SquadMember) error {
	if err := s.client.do(ctx, http.MethodPost, squadMembersPath(squadID), member, nil); err != nil {
		return fmt.Errorf("add %s %q to squad %q: %w", member.MemberType, member.MemberID, squadID, err)
	}
	return nil
}

// RemoveMember removes a member from a squad. The leader cannot be removed.
//
// DELETE /api/squads/{id}/members
//
//upstream:handler RemoveSquadMember
func (s *SquadsService) RemoveMember(ctx context.Context, squadID SquadID, member SquadMemberKey) error {
	if err := s.client.do(ctx, http.MethodDelete, squadMembersPath(squadID), member, nil); err != nil {
		return fmt.Errorf("remove %s %q from squad %q: %w", member.MemberType, member.MemberID, squadID, err)
	}
	return nil
}

// UpdateMemberRole sets the role of an existing member.
//
// PATCH /api/squads/{id}/members/role
//
//upstream:handler UpdateSquadMemberRole
func (s *SquadsService) UpdateMemberRole(ctx context.Context, squadID SquadID, member SquadMember) error {
	if err := s.client.do(ctx, http.MethodPatch, squadMembersPath(squadID)+"/role", member, nil); err != nil {
		return fmt.Errorf("update role of %s %q in squad %q: %w", member.MemberType, member.MemberID, squadID, err)
	}
	return nil
}
