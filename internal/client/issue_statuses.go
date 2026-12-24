package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// IssueStatusCategory is the lifecycle category of an issue status, in the
// form create takes it.
type IssueStatusCategory string

const (
	// IssueStatusUnstarted is work not begun.
	IssueStatusUnstarted IssueStatusCategory = "unstarted"
	// IssueStatusStarted is work under way.
	IssueStatusStarted IssueStatusCategory = "started"
	// IssueStatusDone is finished work.
	IssueStatusDone IssueStatusCategory = "done"
	// IssueStatusClosed is work stopped without finishing.
	IssueStatusClosed IssueStatusCategory = "closed"
)

// IssueStatusIcon is the shape an issue status is shown with.
type IssueStatusIcon string

const (
	// IssueStatusIconDefault shows the category's default shape.
	IssueStatusIconDefault IssueStatusIcon = ""
	// IssueStatusIconDotted is a dotted circle.
	IssueStatusIconDotted IssueStatusIcon = "dotted"
	// IssueStatusIconCircle is an empty circle.
	IssueStatusIconCircle IssueStatusIcon = "circle"
	// IssueStatusIconHalf is a half-filled circle.
	IssueStatusIconHalf IssueStatusIcon = "half"
	// IssueStatusIconThreeQuarters is a three-quarters-filled circle.
	IssueStatusIconThreeQuarters IssueStatusIcon = "three_quarters"
	// IssueStatusIconCheck is a check mark.
	IssueStatusIconCheck IssueStatusIcon = "check"
	// IssueStatusIconSlash is a slashed circle.
	IssueStatusIconSlash IssueStatusIcon = "slash"
	// IssueStatusIconCross is a cross.
	IssueStatusIconCross IssueStatusIcon = "cross"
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
	// Icon is the status's shape.
	Icon IssueStatusIcon `json:"icon"`
	// IsSystem is true for the built-in statuses, which cannot be changed.
	IsSystem bool `json:"is_system"`
	// ArchivedAt is set once the status is archived, which is what DELETE
	// does.
	ArchivedAt *time.Time `json:"archived_at"`
}

// LifecycleCategory returns the status's category as create takes it. A
// value it does not know is returned unchanged.
//
// The mapping mirrors issuestatus.WireCategory upstream.
func (s *IssueStatus) LifecycleCategory() IssueStatusCategory {
	switch s.Category {
	case "backlog", "todo":
		return IssueStatusUnstarted
	case "in_progress", "in_review", "blocked":
		return IssueStatusStarted
	case "cancelled":
		return IssueStatusClosed
	default:
		return IssueStatusCategory(s.Category)
	}
}

// CreateIssueStatusRequest is the body of POST /api/issue-statuses. Fields
// mean the same as on IssueStatus. The key is left out, so the server
// derives one from the name that no status, archived or not, holds.
//
//upstream:type CreateIssueStatusRequest
type CreateIssueStatusRequest struct {
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	Category    IssueStatusCategory `json:"category"`
	Color       string              `json:"color"`
	Icon        IssueStatusIcon     `json:"icon,omitempty"`
}

// UpdateIssueStatusRequest is the body of PATCH /api/issue-statuses/{id}. A
// nil field is left unchanged (see the package docs). Key and category cannot
// change.
//
//upstream:type UpdateIssueStatusRequest
type UpdateIssueStatusRequest struct {
	Name        *string          `json:"name,omitempty"`
	Description *string          `json:"description,omitempty"`
	Color       *string          `json:"color,omitempty"`
	Icon        *IssueStatusIcon `json:"icon,omitempty"`
}

// IssueStatusesService is the /api/issue-statuses endpoints. Reach it as
// Client.IssueStatuses.
type IssueStatusesService struct {
	client *Client
}

func issueStatusPath(id IssueStatusID) string {
	return "/api/issue-statuses/" + url.PathEscape(string(id))
}

// issueStatusesPath lists every status, archived ones included.
const issueStatusesPath = "/api/issue-statuses?include_archived=true"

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
	if err := s.client.do(ctx, http.MethodGet, issueStatusesPath, nil, &response); err != nil {
		return nil, fmt.Errorf("list issue statuses: %w", err)
	}
	return response.Statuses, nil
}

// GetActive returns the active status with the given ID. A status that is
// archived counts as gone: both answer a 404 (IsNotFound) built by the
// client. The server has no endpoint that reads one status, so it lists the
// catalog.
//
// GET /api/issue-statuses?include_archived=true
//
//upstream:handler ListIssueStatuses
func (s *IssueStatusesService) GetActive(ctx context.Context, id IssueStatusID) (*IssueStatus, error) {
	statuses, err := s.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("get active issue status %q: %w", id, err)
	}
	status := findInList(statuses, func(status IssueStatus) bool { return sameID(status.ID, id) && status.ArchivedAt == nil })
	if status == nil {
		return nil, fmt.Errorf("get active issue status %q: %w", id, notFoundInList(issueStatusesPath, "active issue status not found"))
	}
	return status, nil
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
// message naming the issue count or the workflow. An unknown ID is a 404
// (IsNotFound).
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
