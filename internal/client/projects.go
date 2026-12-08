package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// ProjectStatus is where a project stands.
//
// Upstream: validProjectStatuses in server/internal/handler/project.go.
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
//
// Upstream: validProjectPriorities in server/internal/handler/project.go.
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
//
// Upstream: VisibilityWorkspace and VisibilityPrivate in
// server/internal/projectaccess.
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
}

// UpdateProjectRequest is the body of PUT /api/projects/{id}.
//
// Unlike other update requests, it is the whole project: every field is
// sent. The server clears a nullable field it receives as null, so a nil
// Description, Icon, lead or date clears it rather than leaving it unchanged.
//
//upstream:type UpdateProjectRequest
type UpdateProjectRequest struct {
	Title       string           `json:"title"`
	Description *string          `json:"description"`
	Icon        *string          `json:"icon"`
	Status      ProjectStatus    `json:"status"`
	Priority    ProjectPriority  `json:"priority"`
	LeadType    *ProjectLeadType `json:"lead_type"`
	LeadID      *string          `json:"lead_id"`
	StartDate   *string          `json:"start_date"`
	DueDate     *string          `json:"due_date"`
	// Visibility switches who can see the project; empty leaves it as is.
	Visibility ProjectVisibility `json:"visibility,omitempty"`
	// MemberIDs adds members to a project that is or becomes private. It
	// never removes one; RemoveMember does.
	MemberIDs []MemberID `json:"member_ids,omitempty"`
}

// ProjectsService is the /api/projects endpoints. Reach it as
// Client.Projects.
type ProjectsService struct {
	client *Client
}

func projectPath(id ProjectID) string {
	return "/api/projects/" + url.PathEscape(string(id))
}

func projectMembersPath(id ProjectID) string {
	return projectPath(id) + "/members"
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

// Update replaces the project with request and returns it.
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
func (s *ProjectsService) ListMembers(ctx context.Context, id ProjectID) ([]MemberID, error) {
	var response struct {
		Members []projectMemberJSON `json:"members"`
	}
	if err := s.client.do(ctx, http.MethodGet, projectMembersPath(id), nil, &response); err != nil {
		return nil, fmt.Errorf("list members of project %q: %w", id, err)
	}
	ids := make([]MemberID, len(response.Members))
	for i, member := range response.Members {
		ids[i] = member.UserID
	}
	return ids, nil
}

// projectMemberJSON is one entry of the project member list.
//
//upstream:type ProjectMemberResponse
type projectMemberJSON struct {
	UserID MemberID `json:"user_id"`
}

// RemoveMember removes a member from the project. A user who is not a
// member is a 404 (IsNotFound); the project lead is a 409.
//
// DELETE /api/projects/{id}/members/{userId}
//
//upstream:handler RemoveProjectMember
func (s *ProjectsService) RemoveMember(ctx context.Context, id ProjectID, userID MemberID) error {
	if err := s.client.do(ctx, http.MethodDelete, projectMembersPath(id)+"/"+url.PathEscape(string(userID)), nil, nil); err != nil {
		return fmt.Errorf("remove member %q from project %q: %w", userID, id, err)
	}
	return nil
}
