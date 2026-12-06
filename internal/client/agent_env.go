package client

import (
	"context"
	"fmt"
	"net/http"
)

// agentEnvJSON is the body of GET and PUT /api/agents/{id}/env.
//
// The server also sends agent_id in the response, which only restates the
// ID in the path. It is not decoded.
//
//upstream:type AgentEnvResponse
//upstream:type UpdateAgentEnvRequest
type agentEnvJSON struct {
	CustomEnv map[string]string `json:"custom_env"`
}

// GetEnv returns the agent's environment variables in plain text. Values are
// secrets. Only the agent's owner or a workspace admin may read them, and
// the server records every read in the workspace audit log.
//
// GET /api/agents/{id}/env
//
//upstream:handler GetAgentEnv
func (s *AgentsService) GetEnv(ctx context.Context, id AgentID) (map[string]string, error) {
	var body agentEnvJSON
	if err := s.client.do(ctx, http.MethodGet, agentPath(id)+"/env", nil, &body); err != nil {
		return nil, fmt.Errorf("get env of agent %q: %w", id, err)
	}
	return body.CustomEnv, nil
}

// SetEnv replaces every environment variable of the agent with env. A key
// missing from env is removed; an empty map removes them all.
//
// A value of "****" keeps the stored value of that key, so never send it as
// a real value.
//
// PUT /api/agents/{id}/env
//
//upstream:handler UpdateAgentEnv
func (s *AgentsService) SetEnv(ctx context.Context, id AgentID, env map[string]string) error {
	body := agentEnvJSON{CustomEnv: env}
	if body.CustomEnv == nil {
		// A null custom_env would not be a map; send {} to clear them all.
		body.CustomEnv = map[string]string{}
	}
	if err := s.client.do(ctx, http.MethodPut, agentPath(id)+"/env", body, nil); err != nil {
		return fmt.Errorf("set env of agent %q: %w", id, err)
	}
	return nil
}
