package client

import (
	"context"
	"fmt"
	"net/http"
)

// setAgentSkillsJSON is the body of PUT /api/agents/{id}/skills.
//
//upstream:type SetAgentSkillsRequest
type setAgentSkillsJSON struct {
	SkillIDs []SkillID `json:"skill_ids"`
}

// SetSkills replaces every skill binding of the agent with skillIDs. A skill
// missing from skillIDs is unbound; an empty slice unbinds them all. Every
// skill must belong to the agent's workspace.
//
// The response lists the bound skills, but Agent.Skills already carries
// them, so it is not decoded.
//
// PUT /api/agents/{id}/skills
//
//upstream:handler SetAgentSkills
func (s *AgentsService) SetSkills(ctx context.Context, id AgentID, skillIDs []SkillID) error {
	body := setAgentSkillsJSON{SkillIDs: skillIDs}
	if body.SkillIDs == nil {
		// A null skill_ids would not be a list; send [] to unbind them all.
		body.SkillIDs = []SkillID{}
	}
	if err := s.client.do(ctx, http.MethodPut, agentPath(id)+"/skills", body, nil); err != nil {
		return fmt.Errorf("set skills of agent %q: %w", id, err)
	}
	return nil
}
