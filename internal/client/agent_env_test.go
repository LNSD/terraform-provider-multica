package client

import (
	"net/http"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAgentsEnv_WithID_ReturnsCustomEnv(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents/a-1/env", http.StatusOK, agentEnvJSON{CustomEnv: map[string]string{"API_KEY": "secret"}})
	c := newClient(t, server.URL)
	id := AgentID("a-1")

	//* When
	env, err := c.Agents.GetEnv(t.Context(), id)

	//* Then
	if err != nil {
		t.Fatalf("Agents.GetEnv() error = %v, want nil", err)
	}
	if env["API_KEY"] != "secret" {
		t.Errorf("env[API_KEY] = %q, want %q", env["API_KEY"], "secret")
	}
}

func TestAgentsSetEnv_WithNilMap_SendsEmptyObject(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/agents/a-1/env", http.StatusOK, agentEnvJSON{CustomEnv: map[string]string{}})
	c := newClient(t, server.URL)
	var env map[string]string

	//* When
	err := c.Agents.SetEnv(t.Context(), AgentID("a-1"), env)

	//* Then
	if err != nil {
		t.Fatalf("Agents.SetEnv() error = %v, want nil", err)
	}
	if body := string(server.Requests()[0].Body); body != `{"custom_env":{}}` {
		t.Errorf("request body = %s, want {\"custom_env\":{}}", body)
	}
}
