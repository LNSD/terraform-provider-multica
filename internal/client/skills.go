package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Skill is a workspace skill, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type SkillResponse
type Skill struct {
	// ID is the skill's UUID.
	ID SkillID `json:"id"`
	// Name is unique within the workspace.
	Name string `json:"name"`
	// Description is a free-text summary, "" when unset.
	Description string `json:"description"`
	// Content is the body of the skill's SKILL.md.
	Content string `json:"content"`
}

// SkillWithFiles is a skill with its supporting files, as the detail,
// create and update endpoints return it.
//
//upstream:type SkillWithFilesResponse
type SkillWithFiles struct {
	Skill
	// Files are the supporting files next to SKILL.md.
	Files []SkillFile `json:"files"`
}

// SkillFile is one supporting file of a skill, as the server returns it.
//
//upstream:type SkillFileResponse
type SkillFile struct {
	// Path is relative to the skill's directory, for example
	// "scripts/run.sh".
	Path string `json:"path"`
	// Content is the file body.
	Content string `json:"content"`
}

// SkillFileRequest is one supporting file to write. Its path has been
// checked by NewSkillFilePath.
//
//upstream:type CreateSkillFileRequest
type SkillFileRequest struct {
	Path    SkillFilePath `json:"path"`
	Content string        `json:"content"`
}

// CreateSkillRequest is the body of POST /api/skills. Fields mean the same
// as on Skill.
//
//upstream:type CreateSkillRequest
type CreateSkillRequest struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Content     string             `json:"content"`
	Files       []SkillFileRequest `json:"files,omitempty"`
}

// UpdateSkillRequest is the body of PUT /api/skills/{id}. A nil field is
// left unchanged (see the package docs).
//
// Files replaces every supporting file when non-nil: a file missing from it
// is deleted, and an empty slice deletes them all.
//
//upstream:type UpdateSkillRequest
type UpdateSkillRequest struct {
	Name        *string             `json:"name,omitempty"`
	Description *string             `json:"description,omitempty"`
	Content     *string             `json:"content,omitempty"`
	Files       *[]SkillFileRequest `json:"files,omitempty"`
}

// SkillsService is the /api/skills endpoints. Reach it as Client.Skills.
type SkillsService struct {
	client *Client
}

func skillPath(id SkillID) string {
	return "/api/skills/" + url.PathEscape(string(id))
}

// List returns every skill in the workspace. The list carries no SKILL.md
// body, so Content is "".
//
// The response is a JSON array.
//
// GET /api/skills
//
//upstream:handler ListSkills
func (s *SkillsService) List(ctx context.Context) ([]Skill, error) {
	var skills []Skill
	if err := s.client.do(ctx, http.MethodGet, "/api/skills", nil, &skills); err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}
	return skills, nil
}

// Get returns one skill with its files. An unknown ID is a 404 (IsNotFound).
//
// GET /api/skills/{id}
//
//upstream:handler GetSkill
func (s *SkillsService) Get(ctx context.Context, id SkillID) (*SkillWithFiles, error) {
	var skill SkillWithFiles
	if err := s.client.do(ctx, http.MethodGet, skillPath(id), nil, &skill); err != nil {
		return nil, fmt.Errorf("get skill %q: %w", id, err)
	}
	return &skill, nil
}

// Create creates a skill and returns it with its files. A name already taken
// is a 409.
//
// POST /api/skills
//
//upstream:handler CreateSkill
func (s *SkillsService) Create(ctx context.Context, request CreateSkillRequest) (*SkillWithFiles, error) {
	var skill SkillWithFiles
	if err := s.client.do(ctx, http.MethodPost, "/api/skills", request, &skill); err != nil {
		return nil, fmt.Errorf("create skill %q: %w", request.Name, err)
	}
	return &skill, nil
}

// Update changes the non-nil fields of request and returns the skill with
// its files.
//
// PUT /api/skills/{id}
//
//upstream:handler UpdateSkill
func (s *SkillsService) Update(ctx context.Context, id SkillID, request UpdateSkillRequest) (*SkillWithFiles, error) {
	var skill SkillWithFiles
	if err := s.client.do(ctx, http.MethodPut, skillPath(id), request, &skill); err != nil {
		return nil, fmt.Errorf("update skill %q: %w", id, err)
	}
	return &skill, nil
}

// Delete deletes a skill, its files, and its bindings to agents. An unknown
// ID is a 404 (IsNotFound).
//
// DELETE /api/skills/{id}
//
//upstream:handler DeleteSkill
func (s *SkillsService) Delete(ctx context.Context, id SkillID) error {
	if err := s.client.do(ctx, http.MethodDelete, skillPath(id), nil, nil); err != nil {
		return fmt.Errorf("delete skill %q: %w", id, err)
	}
	return nil
}
