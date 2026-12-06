package client

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestAgentsEnv_WithID_ReturnsCustomEnv(t *testing.T) {
	//* Given
	var method, path string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		respond(t, w, http.StatusOK, `{"agent_id":"a-1","custom_env":{"API_KEY":"secret"}}`)
	})
	id := AgentID("a-1")

	//* When
	env, err := c.Agents.Env(context.Background(), id)

	//* Then
	if err != nil {
		t.Fatalf("Agents.Env() error = %v, want nil", err)
	}
	if method != http.MethodGet || path != "/api/agents/a-1/env" {
		t.Errorf("request = %s %s, want GET /api/agents/a-1/env", method, path)
	}
	if env["API_KEY"] != "secret" {
		t.Errorf("env[API_KEY] = %q, want %q", env["API_KEY"], "secret")
	}
}

func TestAgentsSetEnv_WithNilMap_SendsEmptyObject(t *testing.T) {
	//* Given
	var method, body string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		body = string(raw)
		respond(t, w, http.StatusOK, `{"agent_id":"a-1","custom_env":{}}`)
	})
	var env map[string]string

	//* When
	err := c.Agents.SetEnv(context.Background(), AgentID("a-1"), env)

	//* Then
	if err != nil {
		t.Fatalf("Agents.SetEnv() error = %v, want nil", err)
	}
	if method != http.MethodPut || body != `{"custom_env":{}}` {
		t.Errorf("request = %s %s, want PUT {\"custom_env\":{}}", method, body)
	}
}
