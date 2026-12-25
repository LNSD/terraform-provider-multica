data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "reviewer" {
  name       = "Reviewer"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_mcp_server" "docs" {
  name = "docs"
  config = jsonencode({
    url = "https://docs.example.com/mcp"
  })
}

resource "multica_agent_mcp_server" "reviewer_docs" {
  agent_id  = multica_agent.reviewer.id
  server_id = multica_mcp_server.docs.id
}
