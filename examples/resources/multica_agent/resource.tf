data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "reviewer" {
  name         = "Reviewer"
  description  = "Reviews pull requests"
  instructions = "Review the pull request and report correctness bugs."
  avatar_url   = "https://example.com/reviewer.png"
  runtime_id   = data.multica_runtime.laptop.id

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

  conversation_starters = [
    { label = "Review", prompt = "Review the newest open pull request." },
  ]
  tool_details_visibility    = "restricted"
  composio_toolkit_allowlist = ["github"]
}

variable "github_token" {
  type      = string
  sensitive = true
}
