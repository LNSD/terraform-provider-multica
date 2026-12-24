package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// LabelOwner is the agent or skill a label is attached to. Build it with
// AgentLabelOwner or SkillLabelOwner. The zero value names no object: a
// call carrying it is refused with errZeroLabelOwner before any request is
// sent.
type LabelOwner struct {
	// path is the object's API path, e.g. /api/agents/{id}.
	path string
	// description names the object in errors, e.g. agent "<id>".
	description string
}

// AgentLabelOwner is the agent with the given ID, as a label owner.
func AgentLabelOwner(id AgentID) LabelOwner {
	return LabelOwner{path: agentPath(id), description: fmt.Sprintf("agent %q", id)}
}

// SkillLabelOwner is the skill with the given ID, as a label owner.
func SkillLabelOwner(id SkillID) LabelOwner {
	return LabelOwner{path: skillPath(id), description: fmt.Sprintf("skill %q", id)}
}

// errZeroLabelOwner is returned for a call carrying a LabelOwner{}.
var errZeroLabelOwner = errors.New("multica client: label owner must be built with AgentLabelOwner or SkillLabelOwner")

// attachLabelJSON is the body of POST /api/agents/{id}/labels and
// POST /api/skills/{id}/labels.
//
//upstream:type AttachLabelRequest
type attachLabelJSON struct {
	LabelID LabelID `json:"label_id"`
}

func labelAttachmentsPath(owner LabelOwner) string {
	return owner.path + "/labels"
}

func labelAttachmentPath(owner LabelOwner, id LabelID) string {
	return labelAttachmentsPath(owner) + "/" + url.PathEscape(string(id))
}

// ListAttached returns the IDs of the labels attached to owner. An unknown
// owner is a 404 (IsNotFound).
//
// GET /api/agents/{id}/labels
// GET /api/skills/{id}/labels
//
//upstream:handler ListLabelsForAgent
//upstream:handler ListLabelsForSkill
func (s *LabelsService) ListAttached(ctx context.Context, owner LabelOwner) ([]LabelID, error) {
	if owner.path == "" {
		return nil, fmt.Errorf("list labels: %w", errZeroLabelOwner)
	}
	var response struct {
		Labels []Label `json:"labels"`
	}
	if err := s.client.do(ctx, http.MethodGet, labelAttachmentsPath(owner), nil, &response); err != nil {
		return nil, fmt.Errorf("list labels of %s: %w", owner.description, err)
	}
	ids := make([]LabelID, len(response.Labels))
	for i, label := range response.Labels {
		ids[i] = label.ID
	}
	return ids, nil
}

// Attach attaches a label to owner. The label's resource type must match
// the owner's kind. Attaching a label already there changes nothing. A label
// of another resource type or workspace is a 404.
//
// POST /api/agents/{id}/labels
// POST /api/skills/{id}/labels
//
//upstream:handler AttachLabelToAgent
//upstream:handler AttachLabelToSkill
func (s *LabelsService) Attach(ctx context.Context, owner LabelOwner, id LabelID) error {
	if owner.path == "" {
		return fmt.Errorf("attach label %q: %w", id, errZeroLabelOwner)
	}
	if err := s.client.do(ctx, http.MethodPost, labelAttachmentsPath(owner), attachLabelJSON{LabelID: id}, nil); err != nil {
		return fmt.Errorf("attach label %q to %s: %w", id, owner.description, err)
	}
	return nil
}

// Detach detaches a label from owner; the label stays. Detaching a label
// that is not attached changes nothing.
//
// DELETE /api/agents/{id}/labels/{labelId}
// DELETE /api/skills/{id}/labels/{labelId}
//
//upstream:handler DetachLabelFromAgent
//upstream:handler DetachLabelFromSkill
func (s *LabelsService) Detach(ctx context.Context, owner LabelOwner, id LabelID) error {
	if owner.path == "" {
		return fmt.Errorf("detach label %q: %w", id, errZeroLabelOwner)
	}
	if err := s.client.do(ctx, http.MethodDelete, labelAttachmentPath(owner, id), nil, nil); err != nil {
		return fmt.Errorf("detach label %q from %s: %w", id, owner.description, err)
	}
	return nil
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
