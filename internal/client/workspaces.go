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
}

// WorkspacesService is the /api/workspaces endpoints. Reach it as
// Client.Workspaces.
type WorkspacesService struct {
	client *Client
}

// Get returns one workspace by UUID. The token's member must belong to it.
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
