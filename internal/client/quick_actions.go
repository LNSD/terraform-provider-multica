package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// QuickActionAssigneeType is the kind of object a quick action is
// assigned to.
type QuickActionAssigneeType string

const (
	// QuickActionAssigneeAgent assigns the issue to an agent.
	QuickActionAssigneeAgent QuickActionAssigneeType = "agent"
	// QuickActionAssigneeSquad assigns the issue to a squad.
	QuickActionAssigneeSquad QuickActionAssigneeType = "squad"
)

// QuickActionVisibility is who sees a quick action.
type QuickActionVisibility string

const (
	// QuickActionPublic is seen by every member.
	QuickActionPublic QuickActionVisibility = "public"
	// QuickActionPrivate is seen by its creator only.
	QuickActionPrivate QuickActionVisibility = "private"
)

// QuickActionStatus is whether a quick action is offered.
type QuickActionStatus string

const (
	// QuickActionActive is offered on issues.
	QuickActionActive QuickActionStatus = "active"
	// QuickActionArchived is kept but no longer offered.
	QuickActionArchived QuickActionStatus = "archived"
)

// QuickAction is a saved prompt the app runs on an issue: it posts the
// prompt as a comment that calls the assignee.
//
// Only the fields the provider needs are decoded.
//
//upstream:type QuickActionResponse
type QuickAction struct {
	// ID is the action's UUID.
	ID QuickActionID `json:"id"`
	// Name is 1 to 32 characters, trimmed by the server.
	Name string `json:"name"`
	// Description is at most 200 characters, trimmed by the server; "" for
	// none.
	Description string `json:"description"`
	// AssigneeType is what AssigneeID names, or "" for an action with no
	// assignee.
	AssigneeType QuickActionAssigneeType `json:"assignee_type"`
	// AssigneeID is the UUID of the agent or squad, "" with no assignee.
	AssigneeID string `json:"assignee_id"`
	// Prompt is at most 4000 characters, trimmed by the server, and posted
	// verbatim.
	Prompt string `json:"prompt"`
	// Visibility is who sees the action.
	Visibility QuickActionVisibility `json:"visibility"`
	// Status is whether the action is offered.
	Status QuickActionStatus `json:"status"`
}

// CreateQuickActionRequest is the body of POST /api/quick-actions. Fields
// mean the same as on QuickAction. A new action is always active.
//
//upstream:type CreateQuickActionRequest
type CreateQuickActionRequest struct {
	Name         string                  `json:"name"`
	Description  string                  `json:"description"`
	AssigneeType QuickActionAssigneeType `json:"assignee_type"`
	AssigneeID   string                  `json:"assignee_id"`
	Prompt       string                  `json:"prompt"`
	Visibility   QuickActionVisibility   `json:"visibility"`
}

// UpdateQuickActionRequest is the body of PATCH /api/quick-actions/{id}. A
// nil field is left unchanged.
//
//upstream:type UpdateQuickActionRequest
type UpdateQuickActionRequest struct {
	Name         *string                  `json:"name,omitempty"`
	Description  *string                  `json:"description,omitempty"`
	AssigneeType *QuickActionAssigneeType `json:"assignee_type,omitempty"`
	AssigneeID   *string                  `json:"assignee_id,omitempty"`
	Prompt       *string                  `json:"prompt,omitempty"`
	Visibility   *QuickActionVisibility   `json:"visibility,omitempty"`
	Status       *QuickActionStatus       `json:"status,omitempty"`
}

// QuickActionsService is the /api/quick-actions endpoints. Reach it as
// Client.QuickActions.
//
// A private action belongs to its creator: to any other token it does not
// exist.
type QuickActionsService struct {
	client *Client
}

func quickActionPath(id QuickActionID) string {
	return "/api/quick-actions/" + url.PathEscape(string(id))
}

// quickActionsPath lists every action the token's user can see, archived ones included.
const quickActionsPath = "/api/quick-actions?include_archived=true"

// List returns every action the token's user can see, archived ones
// included: the workspace's public actions and their own private ones.
// There is no endpoint for one action; find it in the list.
//
// GET /api/quick-actions?include_archived=true
//
//upstream:handler ListQuickActions
func (s *QuickActionsService) List(ctx context.Context) ([]QuickAction, error) {
	var response struct {
		QuickActions []QuickAction `json:"quick_actions"`
	}
	if err := s.client.do(ctx, http.MethodGet, quickActionsPath, nil, &response); err != nil {
		return nil, fmt.Errorf("list quick actions: %w", err)
	}
	return response.QuickActions, nil
}

// Get returns the action with the given ID, archived or not. An action the token's user cannot see,
// deleted or another user's private action, is a 404 (IsNotFound) built by the client. The server
// has no endpoint that reads one action, so it lists them.
//
// GET /api/quick-actions?include_archived=true
//
//upstream:handler ListQuickActions
func (s *QuickActionsService) Get(ctx context.Context, id QuickActionID) (*QuickAction, error) {
	actions, err := s.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("get quick action %q: %w", id, err)
	}
	action := findInList(actions, func(action QuickAction) bool { return sameID(action.ID, id) })
	if action == nil {
		return nil, fmt.Errorf("get quick action %q: %w", id, notFoundInList(quickActionsPath, "quick action not found"))
	}
	return action, nil
}

// Create creates an active action owned by the token's user and returns it.
// A public action needs a workspace owner or admin, and an assignee every
// member may invoke.
//
// POST /api/quick-actions
//
//upstream:handler CreateQuickAction
func (s *QuickActionsService) Create(ctx context.Context, request CreateQuickActionRequest) (*QuickAction, error) {
	var action QuickAction
	if err := s.client.do(ctx, http.MethodPost, "/api/quick-actions", request, &action); err != nil {
		return nil, fmt.Errorf("create quick action %q: %w", request.Name, err)
	}
	return &action, nil
}

// Update changes the non-nil fields of request and returns the action. An
// unknown ID, or another user's private action, is a 404 (IsNotFound).
//
// PATCH /api/quick-actions/{id}
//
//upstream:handler UpdateQuickAction
func (s *QuickActionsService) Update(ctx context.Context, id QuickActionID, request UpdateQuickActionRequest) (*QuickAction, error) {
	var action QuickAction
	if err := s.client.do(ctx, http.MethodPatch, quickActionPath(id), request, &action); err != nil {
		return nil, fmt.Errorf("update quick action %q: %w", id, err)
	}
	return &action, nil
}

// Delete deletes an action. An unknown ID is a 404 (IsNotFound).
//
// DELETE /api/quick-actions/{id}
//
//upstream:handler DeleteQuickAction
func (s *QuickActionsService) Delete(ctx context.Context, id QuickActionID) error {
	if err := s.client.do(ctx, http.MethodDelete, quickActionPath(id), nil, nil); err != nil {
		return fmt.Errorf("delete quick action %q: %w", id, err)
	}
	return nil
}
