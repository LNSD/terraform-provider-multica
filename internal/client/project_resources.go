package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// ProjectResourceType is the kind of a project resource, which decides the
// shape of its ResourceRef.
type ProjectResourceType string

const (
	// ProjectResourceGitHubRepo is a GitHub repository.
	ProjectResourceGitHubRepo ProjectResourceType = "github_repo"
	// ProjectResourceLocalDirectory is a directory on a daemon's machine.
	ProjectResourceLocalDirectory ProjectResourceType = "local_directory"
)

// ProjectResource is something a project's agents work in, such as a GitHub
// repository, as the server returns it.
//
//upstream:type ProjectResourceResponse
type ProjectResource struct {
	// ID is the resource's UUID.
	ID ProjectResourceID `json:"id"`
	// ProjectID is the project the resource is attached to.
	ProjectID ProjectID `json:"project_id"`
	// ResourceType is the kind of resource.
	ResourceType ProjectResourceType `json:"resource_type"`
	// ResourceRef is the type's JSON payload, as the server normalised it.
	ResourceRef json.RawMessage `json:"resource_ref"`
	// Label is a display name, or nil.
	Label *string `json:"label"`
	// Position orders the project's resources.
	Position int32 `json:"position"`
}

// CreateProjectResourceRequest is the body of POST
// /api/projects/{id}/resources. A nil Position appends the resource.
//
//upstream:type CreateProjectResourceRequest
type CreateProjectResourceRequest struct {
	ResourceType ProjectResourceType `json:"resource_type"`
	ResourceRef  json.RawMessage     `json:"resource_ref"`
	Label        *string             `json:"label,omitempty"`
	Position     *int32              `json:"position,omitempty"`
}

// UpdateProjectResourceRequest is the body of PUT
// /api/projects/{id}/resources/{resourceId}. The type cannot change. Label
// is always sent, so nil clears it; a nil Position is not, and the server
// keeps the one it has.
//
//upstream:type UpdateProjectResourceRequest
type UpdateProjectResourceRequest struct {
	ResourceRef json.RawMessage `json:"resource_ref"`
	Label       *string         `json:"label"`
	Position    *int32          `json:"position,omitempty"`
}

func projectResourcesPath(projectID ProjectID) string {
	return projectPath(projectID) + "/resources"
}

func projectResourcePath(projectID ProjectID, id ProjectResourceID) string {
	return projectResourcesPath(projectID) + "/" + url.PathEscape(string(id))
}

// ListResources returns the resources attached to a project. An unknown
// project is a 404 (IsNotFound).
//
// GET /api/projects/{id}/resources
//
//upstream:handler ListProjectResources
func (s *ProjectsService) ListResources(ctx context.Context, projectID ProjectID) ([]ProjectResource, error) {
	var response struct {
		Resources []ProjectResource `json:"resources"`
	}
	if err := s.client.do(ctx, http.MethodGet, projectResourcesPath(projectID), nil, &response); err != nil {
		return nil, fmt.Errorf("list resources of project %q: %w", projectID, err)
	}
	return response.Resources, nil
}

// CreateResource attaches a resource to a project and returns it.
//
// POST /api/projects/{id}/resources
//
//upstream:handler CreateProjectResource
func (s *ProjectsService) CreateResource(ctx context.Context, projectID ProjectID, request CreateProjectResourceRequest) (*ProjectResource, error) {
	var resource ProjectResource
	if err := s.client.do(ctx, http.MethodPost, projectResourcesPath(projectID), request, &resource); err != nil {
		return nil, fmt.Errorf("attach %s resource to project %q: %w", request.ResourceType, projectID, err)
	}
	return &resource, nil
}

// UpdateResource changes a project resource and returns it.
//
// PUT /api/projects/{id}/resources/{resourceId}
//
//upstream:handler UpdateProjectResource
func (s *ProjectsService) UpdateResource(ctx context.Context, projectID ProjectID, id ProjectResourceID, request UpdateProjectResourceRequest) (*ProjectResource, error) {
	var resource ProjectResource
	if err := s.client.do(ctx, http.MethodPut, projectResourcePath(projectID, id), request, &resource); err != nil {
		return nil, fmt.Errorf("update resource %q of project %q: %w", id, projectID, err)
	}
	return &resource, nil
}

// DeleteResource detaches a resource from a project. An unknown resource is
// a 404 (IsNotFound).
//
// DELETE /api/projects/{id}/resources/{resourceId}
//
//upstream:handler DeleteProjectResource
func (s *ProjectsService) DeleteResource(ctx context.Context, projectID ProjectID, id ProjectResourceID) error {
	if err := s.client.do(ctx, http.MethodDelete, projectResourcePath(projectID, id), nil, nil); err != nil {
		return fmt.Errorf("delete resource %q of project %q: %w", id, projectID, err)
	}
	return nil
}
