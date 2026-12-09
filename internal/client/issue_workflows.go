package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// IssueWorkflowHandlerType says who receives an issue when it enters a step.
//
// Upstream: the Handler* constants in server/internal/issueworkflow.
type IssueWorkflowHandlerType string

const (
	// IssueWorkflowHandlerNone hands the issue to nobody.
	IssueWorkflowHandlerNone IssueWorkflowHandlerType = "none"
	// IssueWorkflowHandlerAgent hands the issue to the agent with the
	// handler's ID.
	IssueWorkflowHandlerAgent IssueWorkflowHandlerType = "agent"
	// IssueWorkflowHandlerSquad hands the issue to the squad with the
	// handler's ID.
	IssueWorkflowHandlerSquad IssueWorkflowHandlerType = "squad"
	// IssueWorkflowHandlerMember hands the issue to the member (user) with
	// the handler's ID.
	IssueWorkflowHandlerMember IssueWorkflowHandlerType = "member"
	// IssueWorkflowHandlerProjectLead hands the issue to the lead of the
	// issue's project.
	IssueWorkflowHandlerProjectLead IssueWorkflowHandlerType = "project_lead"
)

// IssueWorkflowHandler names who receives an issue when it enters a step.
//
//upstream:type IssueWorkflowHandlerPayload
type IssueWorkflowHandler struct {
	Type IssueWorkflowHandlerType `json:"type"`
	// ID is the agent, squad or member; "" for the other types.
	ID string `json:"id,omitempty"`
}

// IssueWorkflowStep is one status of a workflow with its handoff, as the
// server returns it and as a write sends it.
//
//upstream:type IssueWorkflowStepPayload
type IssueWorkflowStep struct {
	// StatusKey is the key of a status of the workspace catalog.
	StatusKey string               `json:"status_key"`
	Handler   IssueWorkflowHandler `json:"handler"`
	// Instructions are given to the handler's run; always "" for
	// IssueWorkflowHandlerNone.
	Instructions string `json:"instructions"`
	// NextStatusKey and BackStatusKey name other steps of the workflow the
	// handler moves the issue to, or "".
	NextStatusKey string `json:"next_status_key,omitempty"`
	BackStatusKey string `json:"back_status_key,omitempty"`
}

// IssueWorkflow is an issue workflow, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type IssueWorkflowResponse
type IssueWorkflow struct {
	ID          IssueWorkflowID `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	// IsDefault is true for the workspace's Default workflow, which projects
	// without a workflow use. It cannot be renamed or deleted.
	IsDefault bool `json:"is_default"`
	// Steps are in board order, as the server arranged them.
	Steps []IssueWorkflowStep `json:"steps"`
}

// IssueWorkflowWriteRequest is the body of POST /api/issue-workflows and
// PATCH /api/issue-workflows/{id}.
//
// Steps replace the workflow's whole list. The server trims every string,
// adds todo, done and cancelled when missing and puts backlog, todo,
// blocked, done and cancelled in fixed places.
//
//upstream:type IssueWorkflowWriteRequest
type IssueWorkflowWriteRequest struct {
	Name string `json:"name"`
	// Description is left unchanged by an update when nil, and "" on
	// create.
	Description *string             `json:"description,omitempty"`
	Steps       []IssueWorkflowStep `json:"steps"`
	// StatusMapping moves the issues on each removed status (key) to another
	// status (value). Only an update of a workflow projects use needs it.
	StatusMapping map[string]string `json:"status_mapping,omitempty"`
}

// StatusMappingPlan says which issues a workflow change would move: the
// statuses issues sit on that the new workflow does not list.
//
//upstream:type workflowMappingPlan
type StatusMappingPlan struct {
	Required []StatusMappingRequirement `json:"required"`
}

// StatusMappingRequirement is one status a change would remove while issues
// still sit on it.
//
//upstream:type StatusMappingRequirement
type StatusMappingRequirement struct {
	StatusKey  string `json:"status_key"`
	IssueCount int64  `json:"issue_count"`
}

// IssueWorkflowsService is the /api/issue-workflows endpoints. Reach it as
// Client.IssueWorkflows.
type IssueWorkflowsService struct {
	client *Client
}

func issueWorkflowPath(id IssueWorkflowID) string {
	return "/api/issue-workflows/" + url.PathEscape(string(id))
}

// List returns the workspace's workflows, Default included. The server
// stores Default on the first list.
//
// GET /api/issue-workflows
//
//upstream:handler ListIssueWorkflows
func (s *IssueWorkflowsService) List(ctx context.Context) ([]IssueWorkflow, error) {
	var response struct {
		Workflows []IssueWorkflow `json:"workflows"`
	}
	if err := s.client.do(ctx, http.MethodGet, "/api/issue-workflows", nil, &response); err != nil {
		return nil, fmt.Errorf("list issue workflows: %w", err)
	}
	return response.Workflows, nil
}

// Get returns one workflow. An unknown ID is a 404 (IsNotFound).
//
// GET /api/issue-workflows/{id}
//
//upstream:handler GetIssueWorkflow
func (s *IssueWorkflowsService) Get(ctx context.Context, id IssueWorkflowID) (*IssueWorkflow, error) {
	var workflow IssueWorkflow
	if err := s.client.do(ctx, http.MethodGet, issueWorkflowPath(id), nil, &workflow); err != nil {
		return nil, fmt.Errorf("get issue workflow %q: %w", id, err)
	}
	return &workflow, nil
}

// Create creates a workflow and returns it. A name another workflow has is a
// 409.
//
// POST /api/issue-workflows
//
//upstream:handler CreateIssueWorkflow
func (s *IssueWorkflowsService) Create(ctx context.Context, request IssueWorkflowWriteRequest) (*IssueWorkflow, error) {
	var workflow IssueWorkflow
	if err := s.client.do(ctx, http.MethodPost, "/api/issue-workflows", request, &workflow); err != nil {
		return nil, fmt.Errorf("create issue workflow %q: %w", request.Name, err)
	}
	return &workflow, nil
}

// Update replaces the workflow's name, description and steps and returns
// it. When projects use the workflow and issues sit on a status the steps
// drop, request.StatusMapping must name where they go, or the server answers
// 409 and changes nothing. PlanUpdate checks the same request without
// writing.
//
// PATCH /api/issue-workflows/{id}
//
//upstream:handler UpdateIssueWorkflow
func (s *IssueWorkflowsService) Update(ctx context.Context, id IssueWorkflowID, request IssueWorkflowWriteRequest) (*IssueWorkflow, error) {
	var workflow IssueWorkflow
	if err := s.client.do(ctx, http.MethodPatch, issueWorkflowPath(id), request, &workflow); err != nil {
		return nil, fmt.Errorf("update issue workflow %q: %w", id, err)
	}
	return &workflow, nil
}

// PlanUpdate checks request as Update would, without writing, and returns
// the statuses whose issues it would move. The status mapping is not
// checked: a 200 says nothing about whether it covers the plan.
//
// PATCH /api/issue-workflows/{id} with dry_run
//
//upstream:handler UpdateIssueWorkflow
func (s *IssueWorkflowsService) PlanUpdate(ctx context.Context, id IssueWorkflowID, request IssueWorkflowWriteRequest) (*StatusMappingPlan, error) {
	// dry_run is not a field of the request, so Update cannot send it.
	body := struct {
		IssueWorkflowWriteRequest
		DryRun bool `json:"dry_run"`
	}{IssueWorkflowWriteRequest: request, DryRun: true}
	var response struct {
		Plan StatusMappingPlan `json:"plan"`
	}
	if err := s.client.do(ctx, http.MethodPatch, issueWorkflowPath(id), body, &response); err != nil {
		return nil, fmt.Errorf("check update of issue workflow %q: %w", id, err)
	}
	return &response.Plan, nil
}

// Delete deletes a workflow. It is a 409 while a project uses it, and a 400
// for the Default workflow. An unknown ID is a 404 (IsNotFound).
//
// DELETE /api/issue-workflows/{id}
//
//upstream:handler DeleteIssueWorkflow
func (s *IssueWorkflowsService) Delete(ctx context.Context, id IssueWorkflowID) error {
	if err := s.client.do(ctx, http.MethodDelete, issueWorkflowPath(id), nil, nil); err != nil {
		return fmt.Errorf("delete issue workflow %q: %w", id, err)
	}
	return nil
}
