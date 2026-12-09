package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// IssueViewScopeType is which issues a view filters. It cannot change
// after creation.
type IssueViewScopeType string

const (
	// IssueViewScopeWorkspace filters every issue of the workspace.
	IssueViewScopeWorkspace IssueViewScopeType = "workspace"
	// IssueViewScopeProject filters the issues of one project.
	IssueViewScopeProject IssueViewScopeType = "project"
	// IssueViewScopeMy filters the issues of the token's user.
	IssueViewScopeMy IssueViewScopeType = "my"
)

// IssueViewScopeVariant narrows a workspace or project view by who the
// issues are assigned to.
type IssueViewScopeVariant string

const (
	// IssueViewScopeMembers keeps issues assigned to members.
	IssueViewScopeMembers IssueViewScopeVariant = "members"
	// IssueViewScopeAgents keeps issues assigned to agents.
	IssueViewScopeAgents IssueViewScopeVariant = "agents"
)

// IssueViewVisibility is who sees an issue view.
type IssueViewVisibility string

const (
	// IssueViewWorkspace is shared with the workspace.
	IssueViewWorkspace IssueViewVisibility = "workspace"
	// IssueViewPrivate is seen by its owner only.
	IssueViewPrivate IssueViewVisibility = "private"
)

// IssueView is a saved issue view: a filter over the workspace's issues and
// the layout it opens in, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type IssueViewResponse
type IssueView struct {
	// ID is the view's UUID.
	ID IssueViewID `json:"id"`
	// OwnerID is the user who created the view.
	OwnerID MemberID `json:"owner_id"`
	// Name is 1 to 80 characters.
	Name string `json:"name"`
	// ScopeType is which issues the view filters.
	ScopeType IssueViewScopeType `json:"scope_type"`
	// ScopeID is the project of an IssueViewScopeProject view, nil
	// otherwise.
	ScopeID *ProjectID `json:"scope_id"`
	// ScopeVariant narrows a workspace or project view, nil for all of its
	// issues.
	ScopeVariant *IssueViewScopeVariant `json:"scope_variant"`
	// Visibility is who sees the view.
	Visibility IssueViewVisibility `json:"visibility"`
	// DefinitionVersion is the format Query and Display are written in. It
	// cannot change after creation.
	DefinitionVersion int64 `json:"definition_version"`
	// Query is the filter, a JSON object the server stores as is.
	Query json.RawMessage `json:"query"`
	// Display is the layout, a JSON object the server stores as is.
	Display json.RawMessage `json:"display"`
	// Revision counts the view's writes. An update must name it.
	Revision int64 `json:"revision"`
}

// CreateIssueViewRequest is the body of POST /api/issue-views. Fields mean
// the same as on IssueView.
//
//upstream:type CreateIssueViewRequest
type CreateIssueViewRequest struct {
	Name              string                 `json:"name"`
	ScopeType         IssueViewScopeType     `json:"scope_type"`
	ScopeID           *ProjectID             `json:"scope_id,omitempty"`
	ScopeVariant      *IssueViewScopeVariant `json:"scope_variant,omitempty"`
	Visibility        IssueViewVisibility    `json:"visibility"`
	DefinitionVersion int64                  `json:"definition_version"`
	Query             json.RawMessage        `json:"query"`
	Display           json.RawMessage        `json:"display"`
}

// UpdateIssueViewRequest is the body of PATCH /api/issue-views/{id}. A nil
// field is left unchanged; an empty ScopeVariant clears it.
// ExpectedRevision is the revision the change was made against, and
// DefinitionVersion the format of Query and Display, which must be the
// stored one.
//
//upstream:type UpdateIssueViewRequest
type UpdateIssueViewRequest struct {
	Name              *string                `json:"name,omitempty"`
	Visibility        *IssueViewVisibility   `json:"visibility,omitempty"`
	ScopeVariant      *IssueViewScopeVariant `json:"scope_variant,omitempty"`
	Query             json.RawMessage        `json:"query,omitempty"`
	Display           json.RawMessage        `json:"display,omitempty"`
	ExpectedRevision  int64                  `json:"expected_revision"`
	DefinitionVersion *int64                 `json:"definition_version,omitempty"`
}

// IssueViewsService is the /api/issue-views endpoints. Reach it as
// Client.IssueViews.
//
// Every call acts as the token's user: a private view is theirs, and only
// they see it.
type IssueViewsService struct {
	client *Client
}

func issueViewPath(id IssueViewID) string {
	return "/api/issue-views/" + url.PathEscape(string(id))
}

// List returns every view the token's user can see: the workspace's shared
// views and their own private ones.
//
// GET /api/issue-views?scope_type=all
//
//upstream:handler ListIssueViews
func (s *IssueViewsService) List(ctx context.Context) ([]IssueView, error) {
	var views []IssueView
	if err := s.client.do(ctx, http.MethodGet, "/api/issue-views?scope_type=all", nil, &views); err != nil {
		return nil, fmt.Errorf("list issue views: %w", err)
	}
	return views, nil
}

// Get returns one view by UUID. An unknown ID, or another user's private
// view, is a 404 (IsNotFound).
//
// GET /api/issue-views/{id}
//
//upstream:handler GetIssueViewByID
func (s *IssueViewsService) Get(ctx context.Context, id IssueViewID) (*IssueView, error) {
	var view IssueView
	if err := s.client.do(ctx, http.MethodGet, issueViewPath(id), nil, &view); err != nil {
		return nil, fmt.Errorf("get issue view %q: %w", id, err)
	}
	return &view, nil
}

// Create creates a view owned by the token's user and returns it.
//
// POST /api/issue-views
//
//upstream:handler CreateIssueView
func (s *IssueViewsService) Create(ctx context.Context, request CreateIssueViewRequest) (*IssueView, error) {
	var view IssueView
	if err := s.client.do(ctx, http.MethodPost, "/api/issue-views", request, &view); err != nil {
		return nil, fmt.Errorf("create issue view %q: %w", request.Name, err)
	}
	return &view, nil
}

// Update changes the non-nil fields of request and returns the view. An
// ExpectedRevision that is not the view's current revision is a 409, and a
// DefinitionVersion other than the stored one a 400.
//
// PATCH /api/issue-views/{id}
//
//upstream:handler UpdateIssueView
func (s *IssueViewsService) Update(ctx context.Context, id IssueViewID, request UpdateIssueViewRequest) (*IssueView, error) {
	var view IssueView
	if err := s.client.do(ctx, http.MethodPatch, issueViewPath(id), request, &view); err != nil {
		return nil, fmt.Errorf("update issue view %q: %w", id, err)
	}
	return &view, nil
}

// Delete deletes a view. An unknown ID is a 404 (IsNotFound).
//
// DELETE /api/issue-views/{id}
//
//upstream:handler DeleteIssueView
func (s *IssueViewsService) Delete(ctx context.Context, id IssueViewID) error {
	if err := s.client.do(ctx, http.MethodDelete, issueViewPath(id), nil, nil); err != nil {
		return fmt.Errorf("delete issue view %q: %w", id, err)
	}
	return nil
}
