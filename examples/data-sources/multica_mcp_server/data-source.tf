# Assign a library MCP server that another configuration manages.
data "multica_mcp_server" "docs" {
  name = "docs"
}

data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "reviewer" {
  name       = "Reviewer"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_agent_mcp_server" "reviewer_docs" {
  agent_id  = multica_agent.reviewer.id
  server_id = data.multica_mcp_server.docs.id
}
