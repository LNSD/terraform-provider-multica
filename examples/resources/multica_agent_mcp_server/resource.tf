resource "multica_agent_mcp_server" "reviewer_docs" {
  agent_id  = multica_agent.reviewer.id
  server_id = multica_mcp_server.docs.id
}
