# A reviewer agent with its skill and an MCP server from the workspace library.
# The server token is write-only, so it never reaches the state.

data "multica_runtime" "this" {
  name = var.runtime_name
}

resource "multica_skill" "review" {
  name        = "${var.name}-review"
  description = "Review a pull request for correctness and readability."
  content     = file("${path.module}/skill/SKILL.md")
}

resource "multica_mcp_server" "github" {
  name = "${var.name}-github"
  config_wo = jsonencode({
    url = "https://api.githubcopilot.com/mcp/"
    headers = {
      Authorization = "Bearer ${var.github_token}"
    }
  })
  config_wo_version = var.github_token_version
}

resource "multica_agent" "this" {
  name         = var.name
  description  = "Reviews pull requests."
  instructions = var.instructions
  runtime_id   = data.multica_runtime.this.id
  skill_ids    = [multica_skill.review.id]
}

resource "multica_agent_mcp_server" "github" {
  agent_id  = multica_agent.this.id
  server_id = multica_mcp_server.github.id
}
