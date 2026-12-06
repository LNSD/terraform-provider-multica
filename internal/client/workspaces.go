package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Workspace is a Multica workspace.
//
// Only the fields the provider needs are decoded.
//
//upstream:type WorkspaceResponse
type Workspace struct {
	// ID is the workspace's UUID.
	ID WorkspaceID `json:"id"`
	// Name is the display name.
	Name string `json:"name"`
	// Slug is the workspace's URL name.
	Slug string `json:"slug"`
	// Description is a free-text summary, or nil when unset.
	Description *string `json:"description"`
	// IssuePrefix starts every issue key in the workspace, as in "GAIA-5".
	IssuePrefix string `json:"issue_prefix"`
	// Repos are the Git repositories registered with the workspace, which
	// agents can check out. The server drops entries with a duplicate URL.
	Repos []WorkspaceRepo `json:"repos"`
	// AvatarURL is the workspace's picture, or nil (or "") when unset. For an
	// image in private storage the server returns a signed URL; see
	// IsServedAvatarURLFor.
	AvatarURL *string `json:"avatar_url"`
}

// WorkspaceRepo is one repository registered with a workspace.
//
//upstream:type workspaceRepoRef
type WorkspaceRepo struct {
	// URL is an http(s) or ssh Git URL, unique within the workspace.
	URL string `json:"url"`
	// Description tells agents what the repository is for. The server trims
	// it.
	Description string `json:"description,omitempty"`
}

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
	// Role is "owner", "admin", "member" or "guest".
	Role string `json:"role"`
	// Name is the user's display name.
	Name string `json:"name"`
	// Email is the user's email address.
	Email string `json:"email"`
}

// updateWorkspaceRepos is the part of PUT /api/workspaces/{id} that sets the
// repositories. The other fields are omitted, so the server leaves them
// unchanged.
//
//upstream:type UpdateWorkspaceRequest
type updateWorkspaceRepos struct {
	Repos []WorkspaceRepo `json:"repos"`
}

// updateWorkspaceAvatar is the part of PUT /api/workspaces/{id} that sets
// the avatar. The other fields are omitted, so the server leaves them
// unchanged.
//
//upstream:type UpdateWorkspaceRequest
type updateWorkspaceAvatar struct {
	AvatarURL string `json:"avatar_url"`
}

// WorkspacesService is the /api/workspaces endpoints. Reach it as
// Client.Workspaces.
type WorkspacesService struct {
	client *Client
}

// Get returns one workspace by UUID. The token's member must belong to it. An
// unknown ID is a 404 (IsNotFound).
//
// GET /api/workspaces/{id}
//
//upstream:handler GetWorkspace
func (s *WorkspacesService) Get(ctx context.Context, id WorkspaceID) (*Workspace, error) {
	var workspace Workspace
	path := "/api/workspaces/" + url.PathEscape(string(id))
	if err := s.client.do(ctx, http.MethodGet, path, nil, &workspace); err != nil {
		return nil, fmt.Errorf("get workspace %q: %w", id, err)
	}
	return &workspace, nil
}

// SetRepos replaces the repositories of the client's workspace with repos.
// A repository not in repos is removed.
//
// Only the owner and admins may update a workspace.
//
// PUT /api/workspaces/{id}
//
//upstream:handler UpdateWorkspace
func (s *WorkspacesService) SetRepos(ctx context.Context, repos []WorkspaceRepo) error {
	id := s.client.workspaceID
	// The server ignores a null list, so "no repositories" must be sent as [].
	if repos == nil {
		repos = []WorkspaceRepo{}
	}
	path := "/api/workspaces/" + url.PathEscape(string(id))
	if err := s.client.do(ctx, http.MethodPut, path, updateWorkspaceRepos{Repos: repos}, nil); err != nil {
		return fmt.Errorf("update repositories of workspace %q: %w", id, err)
	}
	return nil
}

// SetAvatarURL sets the avatar of the client's workspace to avatarURL. An
// empty avatarURL clears it.
//
// Only the owner and admins may update a workspace.
//
// PUT /api/workspaces/{id}
//
//upstream:handler UpdateWorkspace
func (s *WorkspacesService) SetAvatarURL(ctx context.Context, avatarURL string) error {
	id := s.client.workspaceID
	path := "/api/workspaces/" + url.PathEscape(string(id))
	if err := s.client.do(ctx, http.MethodPut, path, updateWorkspaceAvatar{AvatarURL: avatarURL}, nil); err != nil {
		return fmt.Errorf("update avatar of workspace %q: %w", id, err)
	}
	return nil
}

// ListMembers returns the members of the client's workspace.
//
// The server leaves out guests unless the request declares that its client
// can show them. The client does not declare it, so guests are never
// returned.
//
// The response is a JSON array.
//
// GET /api/workspaces/{id}/members
//
//upstream:handler ListMembersWithUser
func (s *WorkspacesService) ListMembers(ctx context.Context) ([]Member, error) {
	id := s.client.workspaceID
	var members []Member
	path := "/api/workspaces/" + url.PathEscape(string(id)) + "/members"
	if err := s.client.do(ctx, http.MethodGet, path, nil, &members); err != nil {
		return nil, fmt.Errorf("list members of workspace %q: %w", id, err)
	}
	return members, nil
}
