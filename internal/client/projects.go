package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/hashicorp/go-version"
)

// ProjectLeadAgentSince is the release that added a project's Lead Agent and
// check-in, Workspace.FeatureFlags and AutopilotChatTurn. Before
// v0.19.2 the server accepts them only while [FeatureMulticaV1] or
// [FeatureNewProject] is on.
var ProjectLeadAgentSince = version.Must(version.NewVersion("v0.17.1"))

// ProjectStatus is where a project stands.
type ProjectStatus string

const (
	// ProjectPlanned is not started yet.
	ProjectPlanned ProjectStatus = "planned"
	// ProjectInProgress is being worked on.
	ProjectInProgress ProjectStatus = "in_progress"
	// ProjectPaused is on hold.
	ProjectPaused ProjectStatus = "paused"
	// ProjectCompleted is finished.
	ProjectCompleted ProjectStatus = "completed"
	// ProjectCancelled was stopped before it finished.
	ProjectCancelled ProjectStatus = "cancelled"
)

// ProjectPriority is a project's priority.
type ProjectPriority string

const (
	// ProjectPriorityUrgent is the highest priority.
	ProjectPriorityUrgent ProjectPriority = "urgent"
	// ProjectPriorityHigh is high priority.
	ProjectPriorityHigh ProjectPriority = "high"
	// ProjectPriorityMedium is medium priority.
	ProjectPriorityMedium ProjectPriority = "medium"
	// ProjectPriorityLow is low priority.
	ProjectPriorityLow ProjectPriority = "low"
	// ProjectPriorityNone means no priority is set.
	ProjectPriorityNone ProjectPriority = "none"
)

// ProjectLeadType says what a project's lead ID names.
type ProjectLeadType string

const (
	// ProjectLeadMember is a workspace member.
	ProjectLeadMember ProjectLeadType = "member"
	// ProjectLeadAgent is an agent.
	ProjectLeadAgent ProjectLeadType = "agent"
)

// ProjectVisibility says who can see a project.
type ProjectVisibility string

const (
	// ProjectVisibilityWorkspace is seen by every workspace member.
	ProjectVisibilityWorkspace ProjectVisibility = "workspace"
	// ProjectVisibilityPrivate is seen by its project members only.
	ProjectVisibilityPrivate ProjectVisibility = "private"
)

// Project is a project in the workspace, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type ProjectResponse
type Project struct {
	// ID is the project's UUID.
	ID ProjectID `json:"id"`
	// Title is the project's name.
	Title string `json:"title"`
	// Description is free text, or nil when unset.
	Description *string `json:"description"`
	// Icon is an emoji or short text shown next to the title, or nil.
	Icon *string `json:"icon"`
	// Status is where the project stands.
	Status ProjectStatus `json:"status"`
	// Priority is the project's priority.
	Priority ProjectPriority `json:"priority"`
	// LeadType says what LeadID is. Nil when the project has no lead.
	LeadType *ProjectLeadType `json:"lead_type"`
	// LeadID is the UUID of the project lead, or nil.
	LeadID *string `json:"lead_id"`
	// StartDate is a calendar day, "YYYY-MM-DD", or nil.
	StartDate *string `json:"start_date"`
	// DueDate is a calendar day, "YYYY-MM-DD", or nil.
	DueDate *string `json:"due_date"`
	// Visibility says who can see the project.
	Visibility ProjectVisibility `json:"visibility"`
	// WorkflowID is the issue workflow the project uses, or nil for the
	// workspace's Default workflow.
	WorkflowID *IssueWorkflowID `json:"workflow_id"`
	// LeadAgentID is the agent that runs the project's chat, or nil. It is
	// separate from LeadType and LeadID.
	//
	//upstream:since v0.17.1
	LeadAgentID *AgentID `json:"lead_agent_id"`
	// CheckinEnabled says whether the Lead Agent checks on the project on a
	// schedule. Nil from a server that predates it.
	//
	//upstream:since v0.17.1
	CheckinEnabled *bool `json:"checkin_enabled"`
	// CheckinIntervalSeconds is how often it checks. Nil from a server that
	// predates it.
	//
	//upstream:since v0.17.1
	CheckinIntervalSeconds *int64 `json:"checkin_interval_seconds"`
}

// CreateProjectRequest is the body of POST /api/projects. Fields mean the
// same as on Project. A nil or empty field gets the server default.
//
//upstream:type CreateProjectRequest
type CreateProjectRequest struct {
	// Title is required.
	Title       string  `json:"title"`
	Description *string `json:"description,omitempty"`
	Icon        *string `json:"icon,omitempty"`
	// Status defaults to ProjectPlanned.
	Status ProjectStatus `json:"status,omitempty"`
	// Priority defaults to ProjectPriorityNone.
	Priority  ProjectPriority  `json:"priority,omitempty"`
	LeadType  *ProjectLeadType `json:"lead_type,omitempty"`
	LeadID    *string          `json:"lead_id,omitempty"`
	StartDate *string          `json:"start_date,omitempty"`
	DueDate   *string          `json:"due_date,omitempty"`
	// Visibility defaults to ProjectVisibilityWorkspace.
	Visibility ProjectVisibility `json:"visibility,omitempty"`
	// MemberIDs are the members of a private project. The server adds the
	// token's user and a member lead itself.
	MemberIDs []MemberID `json:"member_ids,omitempty"`
	// WorkflowID is the issue workflow the project uses; nil uses the
	// workspace's Default workflow. The update request has no such field:
	// SetWorkflow changes it.
	WorkflowID *IssueWorkflowID `json:"workflow_id,omitempty"`
	// LeadAgentID creates the project's chat, owned by the token's user.
	//
	//upstream:since v0.17.1
	LeadAgentID *AgentID `json:"lead_agent_id,omitempty"`
	// CheckinEnabled needs a LeadAgentID when true.
	//
	//upstream:since v0.17.1
	CheckinEnabled *bool `json:"checkin_enabled,omitempty"`
	//upstream:since v0.17.1
	CheckinIntervalSeconds *int64 `json:"checkin_interval_seconds,omitempty"`
}

// UpdateProjectRequest is the body of PUT /api/projects/{id}.
//
// Only the fields it sets are sent; the server keeps every field it does not
// receive. An empty StartDate or DueDate clears the date, and ClearLead
// removes the lead.
//
//upstream:type UpdateProjectRequest
type UpdateProjectRequest struct {
	Title       *string          `json:"title,omitempty"`
	Description *string          `json:"description,omitempty"`
	Icon        *string          `json:"icon,omitempty"`
	Status      *ProjectStatus   `json:"status,omitempty"`
	Priority    *ProjectPriority `json:"priority,omitempty"`
	// LeadType and LeadID are set together; see ClearLead to remove the lead.
	LeadType  *ProjectLeadType `json:"lead_type,omitempty"`
	LeadID    *string          `json:"lead_id,omitempty"`
	StartDate *string          `json:"start_date,omitempty"`
	DueDate   *string          `json:"due_date,omitempty"`
	// ClearLead sends lead_type and lead_id as null, which removes the lead.
	// The server clears a lead only on null; it refuses an empty lead_id.
	// LeadType and LeadID are ignored when it is set.
	ClearLead bool `json:"-"`
	// Visibility switches who can see the project; empty leaves it as is.
	Visibility ProjectVisibility `json:"visibility,omitempty"`
	// MemberIDs adds members to a project that is or becomes private. It
	// never removes one; RemoveMember does.
	MemberIDs []MemberID `json:"member_ids,omitempty"`
	// LeadAgentID sets the Lead Agent. An empty string removes it, archives
	// its chat and turns check-in off. On v0.17.1 through v0.17.3, once the
	// project has a chat, only its owner may send this or a check-in field.
	// From v0.17.4, these fields apply to the token user's own chat. Members
	// who did not create the original chat must set their own Lead Agent
	// before changing check-in.
	//
	//upstream:since v0.17.1
	LeadAgentID *AgentID `json:"lead_agent_id,omitempty"`
	// CheckinEnabled and CheckinIntervalSeconds restart the wait for the
	// next check-in when sent.
	//
	//upstream:since v0.17.1
	CheckinEnabled *bool `json:"checkin_enabled,omitempty"`
	//upstream:since v0.17.1
	CheckinIntervalSeconds *int64 `json:"checkin_interval_seconds,omitempty"`
}

// MarshalJSON encodes the request, with an explicit null lead when
// ClearLead is set.
func (r UpdateProjectRequest) MarshalJSON() ([]byte, error) {
	// fields has the same fields without this method, so encoding it does
	// not recurse.
	type fields UpdateProjectRequest
	if !r.ClearLead {
		return json.Marshal(fields(r))
	}
	// The outer lead fields have no omitempty and hide the embedded ones of
	// the same JSON name, so both are sent as null.
	return json.Marshal(struct {
		fields
		LeadType *ProjectLeadType `json:"lead_type"`
		LeadID   *string          `json:"lead_id"`
	}{fields: fields(r)})
}

// SetProjectWorkflowRequest is the body of POST /api/projects/{id}/workflow.
//
//upstream:type SetProjectWorkflowRequest
type SetProjectWorkflowRequest struct {
	// WorkflowID is the workflow to use; nil switches to the workspace's
	// Default workflow.
	WorkflowID *IssueWorkflowID `json:"workflow_id"`
	// StatusMapping moves the project's issues on each status the new
	// workflow does not list (key) to one it lists (value).
	StatusMapping map[string]string `json:"status_mapping,omitempty"`
}

// projectMemberJSON is one entry of the project member list.
//
//upstream:type ProjectMemberResponse
type projectMemberJSON struct {
	UserID MemberID `json:"user_id"`
}

// ProjectsService is the /api/projects endpoints. Reach it as
// Client.Projects.
type ProjectsService struct {
	client *Client
}

func projectPath(id ProjectID) string {
	return "/api/projects/" + url.PathEscape(string(id))
}

func projectMembersPath(projectID ProjectID) string {
	return projectPath(projectID) + "/members"
}

func projectMemberPath(projectID ProjectID, id MemberID) string {
	return projectMembersPath(projectID) + "/" + url.PathEscape(string(id))
}

// List returns the projects the token's member can see, archived projects
// excluded. Without a limit the server returns every match in one page.
//
// GET /api/projects
//
//upstream:handler ListProjects
func (s *ProjectsService) List(ctx context.Context) ([]Project, error) {
	var response struct {
		Projects []Project `json:"projects"`
	}
	if err := s.client.do(ctx, http.MethodGet, "/api/projects", nil, &response); err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return response.Projects, nil
}

// Get returns one project by UUID. An unknown ID, or a private project the
// token's member cannot see, is a 404 (IsNotFound).
//
// GET /api/projects/{id}
//
//upstream:handler GetProject
func (s *ProjectsService) Get(ctx context.Context, id ProjectID) (*Project, error) {
	var project Project
	if err := s.client.do(ctx, http.MethodGet, projectPath(id), nil, &project); err != nil {
		return nil, fmt.Errorf("get project %q: %w", id, err)
	}
	return &project, nil
}

// Create creates a project and returns it.
//
// POST /api/projects
//
//upstream:handler CreateProject
func (s *ProjectsService) Create(ctx context.Context, request CreateProjectRequest) (*Project, error) {
	var project Project
	if err := s.client.do(ctx, http.MethodPost, "/api/projects", request, &project); err != nil {
		return nil, fmt.Errorf("create project %q: %w", request.Title, err)
	}
	return &project, nil
}

// Update changes the fields set in request and returns the project.
//
// PUT /api/projects/{id}
//
//upstream:handler UpdateProject
func (s *ProjectsService) Update(ctx context.Context, id ProjectID, request UpdateProjectRequest) (*Project, error) {
	var project Project
	if err := s.client.do(ctx, http.MethodPut, projectPath(id), request, &project); err != nil {
		return nil, fmt.Errorf("update project %q: %w", id, err)
	}
	return &project, nil
}

// Delete deletes a project. An unknown ID is a 404 (IsNotFound).
//
// DELETE /api/projects/{id}
//
//upstream:handler DeleteProject
func (s *ProjectsService) Delete(ctx context.Context, id ProjectID) error {
	if err := s.client.do(ctx, http.MethodDelete, projectPath(id), nil, nil); err != nil {
		return fmt.Errorf("delete project %q: %w", id, err)
	}
	return nil
}

// ListMembers returns the user IDs of the project's members. Only a private
// project's members can see it, but a workspace-visible project may keep the
// members it had while private.
//
// GET /api/projects/{id}/members
//
//upstream:handler ListProjectMembers
func (s *ProjectsService) ListMembers(ctx context.Context, projectID ProjectID) ([]MemberID, error) {
	var response struct {
		Members []projectMemberJSON `json:"members"`
	}
	if err := s.client.do(ctx, http.MethodGet, projectMembersPath(projectID), nil, &response); err != nil {
		return nil, fmt.Errorf("list members of project %q: %w", projectID, err)
	}
	ids := make([]MemberID, len(response.Members))
	for i, member := range response.Members {
		ids[i] = member.UserID
	}
	return ids, nil
}

// RemoveMember removes a member from the project. A user who is not a
// member is a 404 (IsNotFound); the project lead is a 409.
//
// DELETE /api/projects/{id}/members/{userId}
//
//upstream:handler RemoveProjectMember
func (s *ProjectsService) RemoveMember(ctx context.Context, projectID ProjectID, id MemberID) error {
	if err := s.client.do(ctx, http.MethodDelete, projectMemberPath(projectID, id), nil, nil); err != nil {
		return fmt.Errorf("remove member %q from project %q: %w", id, projectID, err)
	}
	return nil
}

// SetWorkflow switches the project to another issue workflow and returns
// the project. When issues sit on a status the new workflow does not list,
// request.StatusMapping must name where they go, or the server answers 409
// and changes nothing. PlanSetWorkflow checks the same request without
// switching.
//
// POST /api/projects/{id}/workflow
//
//upstream:handler SetProjectWorkflow
func (s *ProjectsService) SetWorkflow(ctx context.Context, id ProjectID, request SetProjectWorkflowRequest) (*Project, error) {
	var response struct {
		Project Project `json:"project"`
	}
	if err := s.client.do(ctx, http.MethodPost, projectPath(id)+"/workflow", request, &response); err != nil {
		return nil, fmt.Errorf("set workflow of project %q: %w", id, err)
	}
	return &response.Project, nil
}

// PlanSetWorkflow checks request as SetWorkflow would, without switching,
// and returns the statuses whose issues it would move. The status mapping
// is not checked.
//
// POST /api/projects/{id}/workflow with dry_run
//
//upstream:handler SetProjectWorkflow
func (s *ProjectsService) PlanSetWorkflow(ctx context.Context, id ProjectID, request SetProjectWorkflowRequest) (*StatusMappingPlan, error) {
	// dry_run is not a field of the request, so SetWorkflow cannot send it.
	body := struct {
		SetProjectWorkflowRequest
		DryRun bool `json:"dry_run"`
	}{SetProjectWorkflowRequest: request, DryRun: true}
	var response struct {
		Plan StatusMappingPlan `json:"plan"`
	}
	if err := s.client.do(ctx, http.MethodPost, projectPath(id)+"/workflow", body, &response); err != nil {
		return nil, fmt.Errorf("plan workflow switch of project %q: %w", id, err)
	}
	return &response.Plan, nil
}
