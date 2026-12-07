variable "name" {
  description = "Name of the agent. The skill and the MCP server are named after it."
  type        = string
  default     = "reviewer"
}

variable "instructions" {
  description = "Instructions of the agent."
  type        = string
  default     = "Review the pull request linked from the issue. Use the review skill."
}

variable "runtime_name" {
  description = "Name of the runtime the agent runs on."
  type        = string
}

variable "github_token" {
  description = "GitHub token for the MCP server. Write-only: it is not stored in state or plan."
  type        = string
  sensitive   = true
  ephemeral   = true
}

variable "github_token_version" {
  description = "Increase it when the token changes, so the provider sends it again."
  type        = number
  default     = 1
}
