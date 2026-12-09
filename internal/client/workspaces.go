package client

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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
	// Context is the text every agent in the workspace receives with its
	// instructions, or nil when unset. The server stores it verbatim.
	Context *string `json:"context"`
	// Settings is the workspace's settings document, key by key.
	Settings WorkspaceSettings `json:"settings"`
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
	// ProjectIDs are a guest's projects that the token's user can see
	// itself. Empty for other roles, and never sent by ListMembers, which
	// leaves guests out.
	ProjectIDs []ProjectID `json:"project_ids"`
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

// WorkspaceUpdate is the part of PUT /api/workspaces/{id} that sets the
// workspace's name, description, context, issue prefix and settings. A nil
// field is omitted, so the server leaves it unchanged; the request's other
// fields (repos, avatar) are never sent.
//
//upstream:type UpdateWorkspaceRequest
type WorkspaceUpdate struct {
	// Name is trimmed by the server and must not be empty.
	Name *string `json:"name,omitempty"`
	// Description is stored verbatim; "" clears it.
	Description *string `json:"description,omitempty"`
	// Context is stored verbatim; "" clears it.
	Context *string `json:"context,omitempty"`
	// IssuePrefix is 1 to 10 uppercase letters or digits. Changing it
	// changes the key of every issue in the workspace.
	IssuePrefix *string `json:"issue_prefix,omitempty"`
	// Settings replaces the whole settings document; the server does not
	// merge it. Start from the document read from the server (see
	// WorkspaceSettings.With) so keys set elsewhere survive. Only nil is
	// omitted; an empty document is sent.
	Settings WorkspaceSettings `json:"settings,omitzero"`
}

// Keys of the workspace settings document the provider manages. Each flag
// counts as on when absent.
const (
	// SettingGitHubEnabled is the GitHub master switch. When off, the other
	// GitHub flags have no effect, but they keep their stored values.
	SettingGitHubEnabled = "github_enabled"
	// SettingGitHubPRSidebarEnabled shows linked pull requests on issues.
	SettingGitHubPRSidebarEnabled = "github_pr_sidebar_enabled"
	// SettingGitHubAutoLinkPRsEnabled links pull requests to the issues
	// they name.
	SettingGitHubAutoLinkPRsEnabled = "github_auto_link_prs_enabled"
	// SettingCoAuthoredByEnabled makes the daemon add a Co-authored-by
	// trailer to agents' commits.
	SettingCoAuthoredByEnabled = "co_authored_by_enabled"
	// SettingPRMergeStatus is "none", or the key of the status an issue
	// moves to when every linked pull request is merged.
	SettingPRMergeStatus = "pr_merge_status"
	// settingPRAutoCompleteEnabled is the retired switch pr_merge_status
	// replaced. The server keeps it in step on every settings write; it
	// only decides pr_merge_status when that key is absent.
	settingPRAutoCompleteEnabled = "pr_auto_complete_enabled"
)

// PRMergeStatusNone leaves an issue's status alone when its pull requests
// are merged.
const PRMergeStatusNone = "none"

// prMergeStatusDone is the default pr_merge_status.
const prMergeStatusDone = "done"

// WorkspaceSettings is the workspace's settings document. Values stay raw,
// so a document read and written back keeps every key it does not change.
type WorkspaceSettings map[string]json.RawMessage

// Flag returns the flag stored under key, or true when it is absent or not
// a boolean, as the server and the daemon read it.
func (s WorkspaceSettings) Flag(key string) bool {
	var on bool
	// Decoding JSON null into a bool succeeds and leaves false, so null is
	// checked apart: it counts as absent.
	if err := json.Unmarshal(s[key], &on); err != nil || string(s[key]) == "null" {
		return true
	}
	return on
}

// PRMergeStatus returns pr_merge_status as the server reads it: trimmed and
// lower-cased, "none" when it is empty or not a string. When the key is
// absent or null, the retired pr_auto_complete_enabled decides: absent, null
// or true means "done", anything else "none".
//
//upstream:func prMergeStatusFromSettings
func (s WorkspaceSettings) PRMergeStatus() string {
	raw, ok := s[SettingPRMergeStatus]
	if !ok || string(raw) == "null" {
		switch legacy, ok := s[settingPRAutoCompleteEnabled]; {
		case !ok, string(legacy) == "null", string(legacy) == "true":
			return prMergeStatusDone
		default:
			return PRMergeStatusNone
		}
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return PRMergeStatusNone
	}
	if key := strings.ToLower(strings.TrimSpace(value)); key != "" {
		return key
	}
	return PRMergeStatusNone
}

// WithFlag returns a copy of s with the flag key set to on.
func (s WorkspaceSettings) WithFlag(key string, on bool) WorkspaceSettings {
	return s.with(key, json.RawMessage(strconv.FormatBool(on)))
}

// WithString returns a copy of s with key set to value.
func (s WorkspaceSettings) WithString(key, value string) WorkspaceSettings {
	return s.with(key, json.RawMessage(strconv.Quote(value)))
}

// with returns a copy of s with key set to raw. s is left unchanged.
func (s WorkspaceSettings) with(key string, raw json.RawMessage) WorkspaceSettings {
	updated := maps.Clone(s)
	if updated == nil {
		updated = WorkspaceSettings{}
	}
	updated[key] = raw
	return updated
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

// Update changes the client's workspace as update says and returns the
// workspace the server holds afterwards.
//
// Only the owner and admins may update a workspace.
//
// PUT /api/workspaces/{id}
//
//upstream:handler UpdateWorkspace
func (s *WorkspacesService) Update(ctx context.Context, update WorkspaceUpdate) (*Workspace, error) {
	id := s.client.workspaceID
	var workspace Workspace
	path := "/api/workspaces/" + url.PathEscape(string(id))
	if err := s.client.do(ctx, http.MethodPut, path, update, &workspace); err != nil {
		return nil, fmt.Errorf("update workspace %q: %w", id, err)
	}
	return &workspace, nil
}

// ListMembers returns the members of the client's workspace.
//
// The server leaves out guests unless the request declares that its client
// can show them. This method does not declare it, so guests are never
// returned: the multica_member(s) data sources have always read the
// workspace without them. WorkspaceMembersService.List includes them.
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
