package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// IssueStatus is an entry of the workspace's issue status catalog, as the
// server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type IssueStatusResponse
type IssueStatus struct {
	// ID is the status's UUID.
	ID IssueStatusID `json:"id"`
	// Key is what issues and workflows store. The server derives it from the
	// name on create and never changes it, not even after archiving.
	Key string `json:"key"`
	// Name is unique among the workspace's active statuses, 1 to 64
	// characters.
	Name string `json:"name"`
	// Description is a free-text summary, "" when unset.
	Description string `json:"description"`
	// Category is the lifecycle category in the server's legacy wire form:
	// a custom status reads "todo", "in_progress", "done" or "cancelled" for
	// unstarted, started, done and closed. See LifecycleCategory.
	Category string `json:"category"`
	// Color is a hex color, normalised by the server to lower-case "#rrggbb".
	Color string `json:"color"`
	// Icon is the status's shape, "" for the category default.
	Icon string `json:"icon"`
	// IsSystem is true for the built-in statuses, which cannot be changed.
	IsSystem bool `json:"is_system"`
	// ArchivedAt is set once the status is archived, which is what DELETE
	// does.
	ArchivedAt *string `json:"archived_at"`
}

// LifecycleCategory returns the status's category as create takes it:
// "unstarted", "started", "done" or "closed". A value it does not know is
// returned unchanged.
//
// The mapping mirrors issuestatus.WireCategory upstream.
func (s *IssueStatus) LifecycleCategory() string {
	switch s.Category {
	case "backlog", "todo":
		return "unstarted"
	case "in_progress", "in_review", "blocked":
		return "started"
	case "cancelled":
		return "closed"
	default:
		return s.Category
	}
}

// CreateIssueStatusRequest is the body of POST /api/issue-statuses. Fields
// mean the same as on IssueStatus. The key is left out, so the server
// derives one from the name that no status, archived or not, holds.
//
//upstream:type CreateIssueStatusRequest
type CreateIssueStatusRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category"`
	Color       string `json:"color"`
	Icon        string `json:"icon,omitempty"`
}

// UpdateIssueStatusRequest is the body of PATCH /api/issue-statuses/{id}. A
// nil field is left unchanged (see the package docs). Key and category cannot
// change.
//
//upstream:type UpdateIssueStatusRequest
type UpdateIssueStatusRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       *string `json:"color,omitempty"`
	Icon        *string `json:"icon,omitempty"`
}

// IssueStatusesService is the /api/issue-statuses endpoints. Reach it as
// Client.IssueStatuses.
type IssueStatusesService struct {
	client *Client
}

func issueStatusPath(id IssueStatusID) string {
	return "/api/issue-statuses/" + url.PathEscape(string(id))
}

// List returns the workspace's whole catalog, archived statuses included.
// The server has no endpoint that reads one status.
//
// GET /api/issue-statuses?include_archived=true
//
//upstream:handler ListIssueStatuses
func (s *IssueStatusesService) List(ctx context.Context) ([]IssueStatus, error) {
	var response struct {
		Statuses []IssueStatus `json:"statuses"`
	}
	if err := s.client.do(ctx, http.MethodGet, "/api/issue-statuses?include_archived=true", nil, &response); err != nil {
		return nil, fmt.Errorf("list issue statuses: %w", err)
	}
	return response.Statuses, nil
}

// GetActive returns the status with the given ID, or nil when there is none
// or it is archived. The server has no endpoint that reads one status, so it
// lists the catalog.
func (s *IssueStatusesService) GetActive(ctx context.Context, id IssueStatusID) (*IssueStatus, error) {
	statuses, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range statuses {
		if statuses[i].ID == id {
			if statuses[i].ArchivedAt != nil {
				return nil, nil
			}
			return &statuses[i], nil
		}
	}
	return nil, nil
}

// Create adds a custom status and returns it. A name an active status already
// has is a 409.
//
// POST /api/issue-statuses
//
//upstream:handler CreateIssueStatus
func (s *IssueStatusesService) Create(ctx context.Context, request CreateIssueStatusRequest) (*IssueStatus, error) {
	var status IssueStatus
	if err := s.client.do(ctx, http.MethodPost, "/api/issue-statuses", request, &status); err != nil {
		return nil, fmt.Errorf("create issue status %q: %w", request.Name, err)
	}
	return &status, nil
}

// Update changes the non-nil fields of request and returns the status. A
// built-in status is a 403, an archived one a 409.
//
// PATCH /api/issue-statuses/{id}
//
//upstream:handler UpdateIssueStatus
func (s *IssueStatusesService) Update(ctx context.Context, id IssueStatusID, request UpdateIssueStatusRequest) (*IssueStatus, error) {
	var status IssueStatus
	if err := s.client.do(ctx, http.MethodPatch, issueStatusPath(id), request, &status); err != nil {
		return nil, fmt.Errorf("update issue status %q: %w", id, err)
	}
	return &status, nil
}

// Archive retires a custom status; there is no way to delete or restore one.
// It is a 409 while an issue has the status or a workflow lists it, with a
// message naming the issue count or the workflow.
//
// DELETE /api/issue-statuses/{id}
//
//upstream:handler ArchiveIssueStatus
func (s *IssueStatusesService) Archive(ctx context.Context, id IssueStatusID) error {
	if err := s.client.do(ctx, http.MethodDelete, issueStatusPath(id), nil, nil); err != nil {
		return fmt.Errorf("archive issue status %q: %w", id, err)
	}
	return nil
}
