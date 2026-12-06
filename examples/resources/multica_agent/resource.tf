resource "multica_agent" "reviewer" {
  name         = "Reviewer"
  description  = "Reviews pull requests"
  instructions = "Review the pull request and report correctness bugs."
  avatar_url   = "https://example.com/reviewer.png"
  runtime_id   = "00000000-0000-0000-0000-000000000000"

  model              = "claude-opus-5-5"
  thinking_level     = "high"
  custom_args        = ["--verbose"]
  invocation_targets = [{ type = "workspace" }]

  max_concurrent_tasks = 2

  custom_env = {
    GITHUB_TOKEN = var.github_token
  }

  mcp_config = jsonencode({
    mcpServers = {}
  })
}

variable "github_token" {
  type      = string
  sensitive = true
}
