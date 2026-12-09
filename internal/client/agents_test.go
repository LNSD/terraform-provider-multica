package client

import (
	"errors"
	"net/http"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAgentsGet_WithID_RequestsAgentPath(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents/a-1", http.StatusOK, Agent{ID: "a-1"})
	c := newClient(t, server.URL)
	id := AgentID("a-1")

	//* When
	_, err := c.Agents.Get(t.Context(), id)

	//* Then
	if err != nil {
		t.Fatalf("Agents.Get() error = %v, want nil", err)
	}
}

func TestAgentsGet_WithTimestampsAndTargets_DecodesThem(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	// The answer is raw JSON: the wire shape is what this test decodes.
	server.Handle("GET /api/agents/a-1", func(w http.ResponseWriter, r *http.Request) {
		respond(t, w, http.StatusOK, `{"id":"a-1","created_at":"2026-12-05T10:00:00Z","archived_at":null,
			"invocation_targets":[{"target_type":"team","target_id":"t-1"}]}`)
	})
	c := newClient(t, server.URL)
	id := AgentID("a-1")

	//* When
	agent, err := c.Agents.Get(t.Context(), id)

	//* Then
	if err != nil {
		t.Fatalf("Agents.Get() error = %v, want nil", err)
	}
	if agent.CreatedAt.Year() != 2026 {
		t.Errorf("CreatedAt = %v, want a time in 2026", agent.CreatedAt)
	}
	if agent.ArchivedAt != nil {
		t.Errorf("ArchivedAt = %v, want nil", agent.ArchivedAt)
	}
	target := agent.InvocationTargets[0]
	if target.Type() != InvocationTargetTeam || target.ID() != "t-1" {
		t.Errorf("target = %s %q, want team %q", target.Type(), target.ID(), "t-1")
	}
}

func TestAgentsGet_WhenServerAnswers404_ReturnsNotFoundError(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents/missing", http.StatusNotFound, errorBody{Error: "agent not found"})
	c := newClient(t, server.URL)
	id := AgentID("missing")

	//* When
	_, err := c.Agents.Get(t.Context(), id)

	//* Then
	if !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false, want true", err)
	}
}

func TestAgentsCreate_WithZeroPermission_ReturnsErrZeroPermissionWithoutSending(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	c := newClient(t, server.URL)
	request := CreateAgentRequest{Name: "Bot", RuntimeID: "r-1", Permission: &Permission{}}

	//* When
	_, err := c.Agents.Create(t.Context(), request)

	//* Then
	if !errors.Is(err, errZeroPermission) {
		t.Errorf("Agents.Create() error = %v, want %v", err, errZeroPermission)
	}
	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("requests sent = %d, want 0", len(requests))
	}
}
