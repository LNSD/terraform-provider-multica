package client

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestAgentsGet_WithID_RequestsAgentPath(t *testing.T) {
	//* Given
	var method, path string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		respond(t, w, http.StatusOK, `{"id":"a-1"}`)
	})
	id := AgentID("a-1")

	//* When
	_, err := c.Agents.Get(context.Background(), id)

	//* Then
	if err != nil {
		t.Fatalf("Agents.Get() error = %v, want nil", err)
	}
	if method != http.MethodGet || path != "/api/agents/a-1" {
		t.Errorf("request = %s %s, want GET /api/agents/a-1", method, path)
	}
}

func TestAgentsGet_WithTimestampsAndTargets_DecodesThem(t *testing.T) {
	//* Given
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		respond(t, w, http.StatusOK, `{"id":"a-1","created_at":"2026-12-05T10:00:00Z","archived_at":null,
			"invocation_targets":[{"target_type":"team","target_id":"t-1"}]}`)
	})
	id := AgentID("a-1")

	//* When
	agent, err := c.Agents.Get(context.Background(), id)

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
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		respond(t, w, http.StatusNotFound, `{"error":"agent not found"}`)
	})
	id := AgentID("missing")

	//* When
	_, err := c.Agents.Get(context.Background(), id)

	//* Then
	if !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false, want true", err)
	}
}

func TestAgentsCreate_WithZeroPermission_ReturnsErrZeroPermissionWithoutSending(t *testing.T) {
	//* Given
	requests := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		respond(t, w, http.StatusOK, `{}`)
	})
	request := CreateAgentRequest{Name: "Bot", RuntimeID: "r-1", Permission: &Permission{}}

	//* When
	_, err := c.Agents.Create(context.Background(), request)

	//* Then
	if !errors.Is(err, ErrZeroPermission) {
		t.Errorf("Agents.Create() error = %v, want %v", err, ErrZeroPermission)
	}
	if requests != 0 {
		t.Errorf("requests sent = %d, want 0", requests)
	}
}
