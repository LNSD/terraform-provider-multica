package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// AutopilotAssigneeType says what an autopilot's assignee ID names.
type AutopilotAssigneeType string

const (
	// AutopilotAssigneeAgent is an agent.
	AutopilotAssigneeAgent AutopilotAssigneeType = "agent"
	// AutopilotAssigneeSquad is a squad, which runs on its leader.
	AutopilotAssigneeSquad AutopilotAssigneeType = "squad"
)

// AutopilotExecutionMode is what an autopilot run does.
type AutopilotExecutionMode string

const (
	// AutopilotCreateIssue files an issue on each run.
	AutopilotCreateIssue AutopilotExecutionMode = "create_issue"
	// AutopilotRunOnly runs the assignee without filing an issue.
	AutopilotRunOnly AutopilotExecutionMode = "run_only"
	// AutopilotChatTurn posts a turn in the chat of the autopilot's project,
	// for its Lead Agent. Added in ProjectLeadAgentSince.
	AutopilotChatTurn AutopilotExecutionMode = "chat_turn"
)

// AutopilotStatus is whether an autopilot fires.
type AutopilotStatus string

const (
	// AutopilotActive fires on its triggers.
	AutopilotActive AutopilotStatus = "active"
	// AutopilotPaused does not fire.
	AutopilotPaused AutopilotStatus = "paused"
	// AutopilotArchived is a deleted autopilot. It can still be read.
	AutopilotArchived AutopilotStatus = "archived"
)

// Autopilot is an autopilot, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type AutopilotResponse
type Autopilot struct {
	// ID is the autopilot's UUID.
	ID AutopilotID `json:"id"`
	// Title is the autopilot's name.
	Title string `json:"title"`
	// Description is the prompt given to the assignee, or nil.
	Description *string `json:"description"`
	// ProjectID is the project its issues are filed in, or nil.
	ProjectID *ProjectID `json:"project_id"`
	// AssigneeType says what AssigneeID names.
	AssigneeType AutopilotAssigneeType `json:"assignee_type"`
	// AssigneeID is the UUID of the agent or squad that does the work.
	AssigneeID string `json:"assignee_id"`
	// Status says whether the autopilot fires.
	Status AutopilotStatus `json:"status"`
	// ExecutionMode is what each run does.
	ExecutionMode AutopilotExecutionMode `json:"execution_mode"`
	// IssueTitleTemplate is the title of the issues it files, or nil.
	IssueTitleTemplate *string `json:"issue_title_template"`
}

// autopilotDetail is the body of GET /api/autopilots/{id}, which wraps the
// autopilot with its triggers and collaborators. Only the autopilot is
// decoded.
type autopilotDetail struct {
	Autopilot Autopilot `json:"autopilot"`
}

// CreateAutopilotRequest is the body of POST /api/autopilots. Fields mean
// the same as on Autopilot. The server creates the autopilot active.
//
//upstream:type CreateAutopilotRequest
type CreateAutopilotRequest struct {
	// Title is required.
	Title              string                 `json:"title"`
	Description        *string                `json:"description,omitempty"`
	ProjectID          *ProjectID             `json:"project_id,omitempty"`
	AssigneeType       AutopilotAssigneeType  `json:"assignee_type"`
	AssigneeID         string                 `json:"assignee_id"`
	ExecutionMode      AutopilotExecutionMode `json:"execution_mode"`
	IssueTitleTemplate *string                `json:"issue_title_template,omitempty"`
}

// UpdateAutopilotRequest is the body of PATCH /api/autopilots/{id}.
//
// Only the fields it sets are sent; the server keeps every field it does not
// receive. An empty Description or IssueTitleTemplate is stored as empty, and
// an empty ProjectID removes the project. Subscribers are not sent, so they
// are left unchanged.
//
//upstream:type UpdateAutopilotRequest
type UpdateAutopilotRequest struct {
	Title              *string                 `json:"title,omitempty"`
	Description        *string                 `json:"description,omitempty"`
	ProjectID          *ProjectID              `json:"project_id,omitempty"`
	AssigneeType       *AutopilotAssigneeType  `json:"assignee_type,omitempty"`
	AssigneeID         *string                 `json:"assignee_id,omitempty"`
	Status             *AutopilotStatus        `json:"status,omitempty"`
	ExecutionMode      *AutopilotExecutionMode `json:"execution_mode,omitempty"`
	IssueTitleTemplate *string                 `json:"issue_title_template,omitempty"`
	// TargetChatSessionID is the chat an AutopilotChatTurn autopilot posts
	// in, as raw JSON. Omitted, the server keeps the current chat and refuses
	// it when ProjectID names another project; null makes it take the
	// project's chat. It is a field of its own rather than a bool that
	// MarshalJSON turns into null, so the contract test checks its name.
	//
	//upstream:since v0.17.1
	TargetChatSessionID json.RawMessage `json:"target_chat_session_id,omitempty"`
}

// AutopilotsService is the /api/autopilots endpoints. Reach it as
// Client.Autopilots.
type AutopilotsService struct {
	client *Client
}

func autopilotPath(id AutopilotID) string {
	return "/api/autopilots/" + url.PathEscape(string(id))
}

// List returns the workspace's autopilots.
//
// GET /api/autopilots
//
//upstream:handler ListAutopilots
func (s *AutopilotsService) List(ctx context.Context) ([]Autopilot, error) {
	var response struct {
		Autopilots []Autopilot `json:"autopilots"`
	}
	if err := s.client.do(ctx, http.MethodGet, "/api/autopilots", nil, &response); err != nil {
		return nil, fmt.Errorf("list autopilots: %w", err)
	}
	return response.Autopilots, nil
}

// Get returns one autopilot by UUID, archived or not. An unknown ID, or one
// in a private project the token's member cannot see, is a 404
// (IsNotFound).
//
// GET /api/autopilots/{id}
//
//upstream:handler GetAutopilot
func (s *AutopilotsService) Get(ctx context.Context, id AutopilotID) (*Autopilot, error) {
	var detail autopilotDetail
	if err := s.client.do(ctx, http.MethodGet, autopilotPath(id), nil, &detail); err != nil {
		return nil, fmt.Errorf("get autopilot %q: %w", id, err)
	}
	return &detail.Autopilot, nil
}

// Create creates an active autopilot and returns it.
//
// POST /api/autopilots
//
//upstream:handler CreateAutopilot
func (s *AutopilotsService) Create(ctx context.Context, request CreateAutopilotRequest) (*Autopilot, error) {
	var autopilot Autopilot
	if err := s.client.do(ctx, http.MethodPost, "/api/autopilots", request, &autopilot); err != nil {
		return nil, fmt.Errorf("create autopilot %q: %w", request.Title, err)
	}
	return &autopilot, nil
}

// Update changes the non-nil fields of request and returns the autopilot.
//
// PATCH /api/autopilots/{id}
//
//upstream:handler UpdateAutopilot
func (s *AutopilotsService) Update(ctx context.Context, id AutopilotID, request UpdateAutopilotRequest) (*Autopilot, error) {
	var autopilot Autopilot
	if err := s.client.do(ctx, http.MethodPatch, autopilotPath(id), request, &autopilot); err != nil {
		return nil, fmt.Errorf("update autopilot %q: %w", id, err)
	}
	return &autopilot, nil
}

// Delete archives an autopilot: it stops firing and its run history is kept.
// An unknown ID is a 404 (IsNotFound).
//
// DELETE /api/autopilots/{id}
//
//upstream:handler DeleteAutopilot
func (s *AutopilotsService) Delete(ctx context.Context, id AutopilotID) error {
	if err := s.client.do(ctx, http.MethodDelete, autopilotPath(id), nil, nil); err != nil {
		return fmt.Errorf("delete autopilot %q: %w", id, err)
	}
	return nil
}
