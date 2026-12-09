package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// MCPServer is an MCP server in the workspace library, as the server returns
// it. The server never returns the server's configuration: it is write-only.
//
// Only the fields the provider needs are decoded.
//
//upstream:type WorkspaceMcpServerResponse
type MCPServer struct {
	// ID is the server's UUID.
	ID MCPServerID `json:"id"`
	// Name is unique in the workspace. The server trims it.
	Name string `json:"name"`
	// Transport is how the server classifies the configuration, for example
	// "stdio" or "http"; an unrecognised explicit type is returned as written.
	Transport string `json:"transport"`
}

// agentMCPServer is one entry of an agent's list of assigned servers.
//
//upstream:type WorkspaceMcpServerResponse
type agentMCPServer struct {
	ID MCPServerID `json:"id"`
	// Enabled is the assignment's toggle. The agent's list always sends it.
	Enabled bool `json:"enabled"`
}

// MCPServerRequest is the body of POST and PUT on a library server. Config
// is the object that sits under a name in `mcpServers`. On update an empty
// Name or Config leaves that field unchanged.
//
//upstream:type WorkspaceMcpServerRequest
type MCPServerRequest struct {
	Name   string          `json:"name,omitempty"`
	Config json.RawMessage `json:"config,omitempty"`
}

// addAgentMCPServer is the body of POST /api/agents/{id}/mcp-servers.
//
//upstream:type AddAgentMcpServerRequest
type addAgentMCPServer struct {
	ServerID MCPServerID `json:"server_id"`
}

// setAgentMCPServerEnabled is the body of PUT
// /api/agents/{id}/mcp-servers/{serverId}/enabled.
//
//upstream:type SetAgentMcpServerEnabledRequest
type setAgentMCPServerEnabled struct {
	Enabled bool `json:"enabled"`
}

// MCPServersService is the workspace MCP library endpoints and the agent
// assignments to them. Reach it as Client.MCPServers.
//
// Only workspace owners and admins may change the library, and never as an
// agent.
type MCPServersService struct {
	client *Client
}

func (s *MCPServersService) libraryPath() string {
	return workspacePath(s.client.workspaceID) + "/mcp-servers"
}

func (s *MCPServersService) mcpServerPath(id MCPServerID) string {
	return s.libraryPath() + "/" + url.PathEscape(string(id))
}

func agentMCPServersPath(agentID AgentID) string {
	return agentPath(agentID) + "/mcp-servers"
}

func agentMCPServerPath(agentID AgentID, id MCPServerID) string {
	return agentMCPServersPath(agentID) + "/" + url.PathEscape(string(id))
}

// List returns the servers of the client's workspace library.
//
// The response is a JSON array.
//
// GET /api/workspaces/{id}/mcp-servers
//
//upstream:handler ListWorkspaceMcpServers
func (s *MCPServersService) List(ctx context.Context) ([]MCPServer, error) {
	var servers []MCPServer
	if err := s.client.do(ctx, http.MethodGet, s.libraryPath(), nil, &servers); err != nil {
		return nil, fmt.Errorf("list MCP servers: %w", err)
	}
	return servers, nil
}

// Get returns one library server. The API has no route for one server, so
// it reads the list; an ID not in it is a 404 (IsNotFound).
//
// GET /api/workspaces/{id}/mcp-servers
//
//upstream:handler ListWorkspaceMcpServers
func (s *MCPServersService) Get(ctx context.Context, id MCPServerID) (*MCPServer, error) {
	servers, err := s.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("get MCP server %q: %w", id, err)
	}
	server, err := findMCPServer(servers, id, s.libraryPath())
	if err != nil {
		return nil, fmt.Errorf("get MCP server %q: %w", id, err)
	}
	return server, nil
}

// Create adds a server to the library and returns it. A name already taken
// is a 409.
//
// POST /api/workspaces/{id}/mcp-servers
//
//upstream:handler CreateWorkspaceMcpServer
func (s *MCPServersService) Create(ctx context.Context, request MCPServerRequest) (*MCPServer, error) {
	var server MCPServer
	if err := s.client.do(ctx, http.MethodPost, s.libraryPath(), request, &server); err != nil {
		return nil, fmt.Errorf("create MCP server %q: %w", request.Name, err)
	}
	return &server, nil
}

// Update changes the name and configuration of a library server and returns
// it. Assignments key off the ID, so they survive a rename.
//
// PUT /api/workspaces/{id}/mcp-servers/{serverId}
//
//upstream:handler UpdateWorkspaceMcpServer
func (s *MCPServersService) Update(ctx context.Context, id MCPServerID, request MCPServerRequest) (*MCPServer, error) {
	var server MCPServer
	path := s.mcpServerPath(id)
	if err := s.client.do(ctx, http.MethodPut, path, request, &server); err != nil {
		return nil, fmt.Errorf("update MCP server %q: %w", id, err)
	}
	return &server, nil
}

// Delete removes a library server and every assignment to it. An unknown ID
// is a 404 (IsNotFound).
//
// DELETE /api/workspaces/{id}/mcp-servers/{serverId}
//
//upstream:handler DeleteWorkspaceMcpServer
func (s *MCPServersService) Delete(ctx context.Context, id MCPServerID) error {
	path := s.mcpServerPath(id)
	if err := s.client.do(ctx, http.MethodDelete, path, nil, nil); err != nil {
		return fmt.Errorf("delete MCP server %q: %w", id, err)
	}
	return nil
}

// GetAssignmentEnabled reports whether a library server assigned to an agent
// is enabled. A server not assigned to the agent, or an unknown agent, is a
// 404 (IsNotFound).
//
// GET /api/agents/{id}/mcp-servers
//
//upstream:handler ListAgentMcpServers
func (s *MCPServersService) GetAssignmentEnabled(ctx context.Context, agentID AgentID, id MCPServerID) (bool, error) {
	var servers []agentMCPServer
	path := agentMCPServersPath(agentID)
	if err := s.client.do(ctx, http.MethodGet, path, nil, &servers); err != nil {
		return false, fmt.Errorf("list MCP servers of agent %q: %w", agentID, err)
	}
	enabled, found := assignmentEnabled(servers, id)
	if !found {
		return false, notFoundInList(path, "MCP server not found")
	}
	return enabled, nil
}

// ListAssigned returns the IDs of the library servers assigned to an agent,
// enabled or not. An unknown agent is a 404 (IsNotFound).
//
// GET /api/agents/{id}/mcp-servers
//
//upstream:handler ListAgentMcpServers
func (s *MCPServersService) ListAssigned(ctx context.Context, agentID AgentID) ([]MCPServerID, error) {
	var servers []agentMCPServer
	if err := s.client.do(ctx, http.MethodGet, agentMCPServersPath(agentID), nil, &servers); err != nil {
		return nil, fmt.Errorf("list MCP servers of agent %q: %w", agentID, err)
	}
	ids := make([]MCPServerID, len(servers))
	for i, server := range servers {
		ids[i] = server.ID
	}
	return ids, nil
}

// Assign assigns a library server to an agent and returns whether the
// assignment is enabled: true when new, unchanged when it already existed. A
// server of another workspace is a 404.
//
// POST /api/agents/{id}/mcp-servers
//
//upstream:handler AddAgentMcpServer
func (s *MCPServersService) Assign(ctx context.Context, agentID AgentID, id MCPServerID) (bool, error) {
	var servers []agentMCPServer
	path := agentMCPServersPath(agentID)
	if err := s.client.do(ctx, http.MethodPost, path, addAgentMCPServer{ServerID: id}, &servers); err != nil {
		return false, fmt.Errorf("assign MCP server %q to agent %q: %w", id, agentID, err)
	}
	enabled, found := assignmentEnabled(servers, id)
	if !found {
		return false, fmt.Errorf("assign MCP server %q to agent %q: POST %s answered without the server", id, agentID, path)
	}
	return enabled, nil
}

// SetEnabled turns an assignment on or off without removing it. A server not
// assigned to the agent is a 404.
//
// PUT /api/agents/{id}/mcp-servers/{serverId}/enabled
//
//upstream:handler SetAgentMcpServerEnabled
func (s *MCPServersService) SetEnabled(ctx context.Context, agentID AgentID, id MCPServerID, enabled bool) error {
	path := agentMCPServerPath(agentID, id) + "/enabled"
	if err := s.client.do(ctx, http.MethodPut, path, setAgentMCPServerEnabled{Enabled: enabled}, nil); err != nil {
		return fmt.Errorf("set MCP server %q of agent %q enabled: %w", id, agentID, err)
	}
	return nil
}

// Unassign removes a library server from an agent; the server itself stays.
// A server not assigned to the agent is a 404 (IsNotFound).
//
// DELETE /api/agents/{id}/mcp-servers/{serverId}
//
//upstream:handler RemoveAgentMcpServer
func (s *MCPServersService) Unassign(ctx context.Context, agentID AgentID, id MCPServerID) error {
	path := agentMCPServerPath(agentID, id)
	if err := s.client.do(ctx, http.MethodDelete, path, nil, nil); err != nil {
		return fmt.Errorf("unassign MCP server %q from agent %q: %w", id, agentID, err)
	}
	return nil
}

// findMCPServer returns the server with id from a list read at path, or a
// 404 APIError when the list does not hold it.
func findMCPServer(servers []MCPServer, id MCPServerID, path string) (*MCPServer, error) {
	for i := range servers {
		if strings.EqualFold(string(servers[i].ID), string(id)) {
			return &servers[i], nil
		}
	}
	return nil, notFoundInList(path, "MCP server not found")
}

// assignmentEnabled returns the toggle of server id in an agent's list, and
// whether the list holds it. The server accepts an upper-case UUID and
// returns lower case, so IDs match ignoring case.
func assignmentEnabled(servers []agentMCPServer, id MCPServerID) (enabled, found bool) {
	for _, server := range servers {
		if strings.EqualFold(string(server.ID), string(id)) {
			return server.Enabled, true
		}
	}
	return false, false
}
