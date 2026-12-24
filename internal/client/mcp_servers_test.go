package client

import (
	"net/http"
	"strings"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestMCPServersGet_WithListedID_ReturnsIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/workspaces/ws-1/mcp-servers", http.StatusOK, []MCPServer{{ID: "m-0"}, {ID: "m-1"}})
	c := newClient(t, server.URL)

	//* When
	got, err := c.MCPServers.Get(t.Context(), MCPServerID("M-1"))

	//* Then
	if err != nil {
		t.Fatalf("MCPServers.Get() error = %v, want nil", err)
	}
	if got.ID != "m-1" {
		t.Errorf("MCPServers.Get().ID = %q, want %q", got.ID, "m-1")
	}
}

func TestMCPServersGet_WithUnlistedID_ReturnsNotFoundNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/workspaces/ws-1/mcp-servers", http.StatusOK, []MCPServer{{ID: "m-0"}})
	c := newClient(t, server.URL)

	//* When
	_, err := c.MCPServers.Get(t.Context(), MCPServerID("M-1"))

	//* Then
	if !IsNotFound(err) {
		t.Fatalf("MCPServers.Get() error = %v, want a 404", err)
	}
	if want := `get MCP server "M-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("MCPServers.Get() error = %q, want prefix %q", err, want)
	}
}

func TestMCPServersGet_WhenListFails_ReturnsErrorNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/workspaces/ws-1/mcp-servers", http.StatusForbidden, errorBody{Error: "forbidden"})
	c := newClient(t, server.URL)

	//* When
	_, err := c.MCPServers.Get(t.Context(), MCPServerID("M-1"))

	//* Then
	if err == nil || IsNotFound(err) {
		t.Fatalf("MCPServers.Get() error = %v, want the list's 403", err)
	}
	if want := `get MCP server "M-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("MCPServers.Get() error = %q, want prefix %q", err, want)
	}
}

func TestMCPServersGetAssignmentEnabled_WithAssignedID_ReturnsItsToggle(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents/a-1/mcp-servers", http.StatusOK, []agentMCPServerJSON{{ID: "m-0"}, {ID: "m-1", Enabled: true}})
	c := newClient(t, server.URL)

	//* When
	got, err := c.MCPServers.GetAssignmentEnabled(t.Context(), AgentID("a-1"), MCPServerID("M-1"))

	//* Then
	if err != nil {
		t.Fatalf("MCPServers.GetAssignmentEnabled() error = %v, want nil", err)
	}
	if !got {
		t.Errorf("MCPServers.GetAssignmentEnabled() = %t, want true", got)
	}
}

func TestMCPServersGetAssignmentEnabled_WithUnassignedID_ReturnsNotFoundNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents/a-1/mcp-servers", http.StatusOK, []agentMCPServerJSON{{ID: "m-0"}})
	c := newClient(t, server.URL)

	//* When
	_, err := c.MCPServers.GetAssignmentEnabled(t.Context(), AgentID("a-1"), MCPServerID("M-1"))

	//* Then
	if !IsNotFound(err) {
		t.Fatalf("MCPServers.GetAssignmentEnabled() error = %v, want a 404", err)
	}
	if want := `get assignment of MCP server "M-1" to agent "a-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("MCPServers.GetAssignmentEnabled() error = %q, want prefix %q", err, want)
	}
}

func TestMCPServersGetAssignmentEnabled_WhenListFails_ReturnsErrorNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents/a-1/mcp-servers", http.StatusForbidden, errorBody{Error: "forbidden"})
	c := newClient(t, server.URL)

	//* When
	_, err := c.MCPServers.GetAssignmentEnabled(t.Context(), AgentID("a-1"), MCPServerID("M-1"))

	//* Then
	if err == nil || IsNotFound(err) {
		t.Fatalf("MCPServers.GetAssignmentEnabled() error = %v, want the list's 403", err)
	}
	if want := `get assignment of MCP server "M-1" to agent "a-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("MCPServers.GetAssignmentEnabled() error = %q, want prefix %q", err, want)
	}
}

func TestMCPServersAssign_WithOtherServerListed_ReturnsItsToggle(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("POST /api/agents/a-1/mcp-servers", http.StatusOK, []agentMCPServerJSON{{ID: "m-0"}, {ID: "m-1", Enabled: true}})
	c := newClient(t, server.URL)

	//* When
	got, err := c.MCPServers.Assign(t.Context(), AgentID("a-1"), MCPServerID("M-1"))

	//* Then
	if err != nil {
		t.Fatalf("MCPServers.Assign() error = %v, want nil", err)
	}
	if !got {
		t.Errorf("MCPServers.Assign() = %t, want true", got)
	}
}
