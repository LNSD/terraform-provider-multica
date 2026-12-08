package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// attachLabel is the body of POST /api/agents/{id}/labels and
// POST /api/skills/{id}/labels.
//
//upstream:type AttachLabelRequest
type attachLabel struct {
	LabelID LabelID `json:"label_id"`
}

// ListAgentLabels returns the IDs of the labels attached to an agent. An
// unknown agent is a 404 (IsNotFound).
//
// GET /api/agents/{id}/labels
//
//upstream:handler ListLabelsForAgent
func (s *LabelsService) ListAgentLabels(ctx context.Context, agentID AgentID) ([]LabelID, error) {
	ids, err := s.listAttached(ctx, agentPath(agentID)+"/labels")
	if err != nil {
		return nil, fmt.Errorf("list labels of agent %q: %w", agentID, err)
	}
	return ids, nil
}

// AttachToAgent attaches an agent label to an agent. Attaching a label
// already there changes nothing. A label of another resource type or
// workspace is a 404.
//
// POST /api/agents/{id}/labels
//
//upstream:handler AttachLabelToAgent
func (s *LabelsService) AttachToAgent(ctx context.Context, agentID AgentID, id LabelID) error {
	if err := s.client.do(ctx, http.MethodPost, agentPath(agentID)+"/labels", attachLabel{LabelID: id}, nil); err != nil {
		return fmt.Errorf("attach label %q to agent %q: %w", id, agentID, err)
	}
	return nil
}

// DetachFromAgent detaches a label from an agent; the label stays. Detaching
// a label that is not attached changes nothing.
//
// DELETE /api/agents/{id}/labels/{labelId}
//
//upstream:handler DetachLabelFromAgent
func (s *LabelsService) DetachFromAgent(ctx context.Context, agentID AgentID, id LabelID) error {
	if err := s.client.do(ctx, http.MethodDelete, agentPath(agentID)+"/labels/"+url.PathEscape(string(id)), nil, nil); err != nil {
		return fmt.Errorf("detach label %q from agent %q: %w", id, agentID, err)
	}
	return nil
}

// ListSkillLabels returns the IDs of the labels attached to a skill. An
// unknown skill is a 404 (IsNotFound).
//
// GET /api/skills/{id}/labels
//
//upstream:handler ListLabelsForSkill
func (s *LabelsService) ListSkillLabels(ctx context.Context, skillID SkillID) ([]LabelID, error) {
	ids, err := s.listAttached(ctx, skillPath(skillID)+"/labels")
	if err != nil {
		return nil, fmt.Errorf("list labels of skill %q: %w", skillID, err)
	}
	return ids, nil
}

// AttachToSkill attaches a skill label to a skill. Attaching a label already
// there changes nothing. A label of another resource type or workspace is a
// 404.
//
// POST /api/skills/{id}/labels
//
//upstream:handler AttachLabelToSkill
func (s *LabelsService) AttachToSkill(ctx context.Context, skillID SkillID, id LabelID) error {
	if err := s.client.do(ctx, http.MethodPost, skillPath(skillID)+"/labels", attachLabel{LabelID: id}, nil); err != nil {
		return fmt.Errorf("attach label %q to skill %q: %w", id, skillID, err)
	}
	return nil
}

// DetachFromSkill detaches a label from a skill; the label stays. Detaching
// a label that is not attached changes nothing.
//
// DELETE /api/skills/{id}/labels/{labelId}
//
//upstream:handler DetachLabelFromSkill
func (s *LabelsService) DetachFromSkill(ctx context.Context, skillID SkillID, id LabelID) error {
	if err := s.client.do(ctx, http.MethodDelete, skillPath(skillID)+"/labels/"+url.PathEscape(string(id)), nil, nil); err != nil {
		return fmt.Errorf("detach label %q from skill %q: %w", id, skillID, err)
	}
	return nil
}

// listAttached reads the labels listed at path and returns their IDs.
func (s *LabelsService) listAttached(ctx context.Context, path string) ([]LabelID, error) {
	var response struct {
		Labels []Label `json:"labels"`
	}
	if err := s.client.do(ctx, http.MethodGet, path, nil, &response); err != nil {
		return nil, err
	}
	ids := make([]LabelID, len(response.Labels))
	for i, label := range response.Labels {
		ids[i] = label.ID
	}
	return ids, nil
}

// HasLabel reports whether ids holds id. The server accepts an upper-case
// UUID and returns lower case, so IDs match ignoring case.
func HasLabel(ids []LabelID, id LabelID) bool {
	for _, candidate := range ids {
		if strings.EqualFold(string(candidate), string(id)) {
			return true
		}
	}
	return false
}
