package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// LabelResourceType is what a label can be attached to.
type LabelResourceType string

const (
	// LabelResourceIssue labels issues.
	LabelResourceIssue LabelResourceType = "issue"
	// LabelResourceAgent labels agents.
	LabelResourceAgent LabelResourceType = "agent"
	// LabelResourceSkill labels skills.
	LabelResourceSkill LabelResourceType = "skill"
)

// LabelResourceTypes are all the types a label can be attached to.
var LabelResourceTypes = []LabelResourceType{LabelResourceIssue, LabelResourceAgent, LabelResourceSkill}

// LabelResourceTypeNames returns LabelResourceTypes as strings.
func LabelResourceTypeNames() []string {
	names := make([]string, len(LabelResourceTypes))
	for i, resourceType := range LabelResourceTypes {
		names[i] = string(resourceType)
	}
	return names
}

// Label is a workspace label, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type LabelResponse
type Label struct {
	// ID is the label's UUID.
	ID LabelID `json:"id"`
	// ResourceType is what the label can be attached to. It cannot change
	// after creation.
	ResourceType LabelResourceType `json:"resource_type"`
	// Name is unique among the workspace's labels of the same resource type,
	// at most 32 characters.
	Name string `json:"name"`
	// Description is a free-text summary, "" when unset.
	Description string `json:"description"`
	// Color is a hex color, normalised by the server to lower-case "#rrggbb".
	Color string `json:"color"`
}

// CreateLabelRequest is the body of POST /api/labels. Fields mean the same
// as on Label. An empty ResourceType makes an issue label.
//
//upstream:type CreateLabelRequest
type CreateLabelRequest struct {
	ResourceType LabelResourceType `json:"resource_type,omitempty"`
	Name         string            `json:"name"`
	Description  string            `json:"description,omitempty"`
	Color        string            `json:"color"`
}

// UpdateLabelRequest is the body of PUT /api/labels/{id}. A nil field is left
// unchanged (see the package docs).
//
//upstream:type UpdateLabelRequest
type UpdateLabelRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       *string `json:"color,omitempty"`
}

// LabelsService is the /api/labels endpoints. Reach it as Client.Labels.
type LabelsService struct {
	client *Client
}

func labelPath(id LabelID) string {
	return "/api/labels/" + url.PathEscape(string(id))
}

// List returns the workspace's labels of one resource type.
//
// GET /api/labels?resource_type={type}
//
//upstream:handler ListLabels
func (s *LabelsService) List(ctx context.Context, resourceType LabelResourceType) ([]Label, error) {
	var response struct {
		Labels []Label `json:"labels"`
	}
	path := "/api/labels?resource_type=" + url.QueryEscape(string(resourceType))
	if err := s.client.do(ctx, http.MethodGet, path, nil, &response); err != nil {
		return nil, fmt.Errorf("list %s labels: %w", resourceType, err)
	}
	return response.Labels, nil
}

// Get returns one label by UUID. An unknown ID is a 404 (IsNotFound).
//
// GET /api/labels/{id}
//
//upstream:handler GetLabel
func (s *LabelsService) Get(ctx context.Context, id LabelID) (*Label, error) {
	var label Label
	if err := s.client.do(ctx, http.MethodGet, labelPath(id), nil, &label); err != nil {
		return nil, fmt.Errorf("get label %q: %w", id, err)
	}
	return &label, nil
}

// Create creates a label and returns it. A name already taken is a 409.
//
// POST /api/labels
//
//upstream:handler CreateLabel
func (s *LabelsService) Create(ctx context.Context, request CreateLabelRequest) (*Label, error) {
	var label Label
	if err := s.client.do(ctx, http.MethodPost, "/api/labels", request, &label); err != nil {
		return nil, fmt.Errorf("create label %q: %w", request.Name, err)
	}
	return &label, nil
}

// Update changes the non-nil fields of request and returns the label.
//
// PUT /api/labels/{id}
//
//upstream:handler UpdateLabel
func (s *LabelsService) Update(ctx context.Context, id LabelID, request UpdateLabelRequest) (*Label, error) {
	var label Label
	if err := s.client.do(ctx, http.MethodPut, labelPath(id), request, &label); err != nil {
		return nil, fmt.Errorf("update label %q: %w", id, err)
	}
	return &label, nil
}

// Delete deletes a label and detaches it from everything it was on. An
// unknown ID is a 404 (IsNotFound).
//
// DELETE /api/labels/{id}
//
//upstream:handler DeleteLabel
func (s *LabelsService) Delete(ctx context.Context, id LabelID) error {
	if err := s.client.do(ctx, http.MethodDelete, labelPath(id), nil, nil); err != nil {
		return fmt.Errorf("delete label %q: %w", id, err)
	}
	return nil
}
