variable "agents" {
  description = "Agents to manage, keyed by a stable name."
  type = map(object({
    name         = string
    description  = optional(string)
    instructions = optional(string)
    model        = optional(string)
  }))
}

variable "runtime" {
  description = "Runtime the agents run on, looked up by name."
  type = object({
    name             = string
    runtime_provider = string
  })
}

data "multica_runtime" "this" {
  name             = var.runtime.name
  runtime_provider = var.runtime.runtime_provider
}

resource "multica_agent" "this" {
  for_each = var.agents

  name         = each.value.name
  description  = each.value.description
  instructions = each.value.instructions
  model        = each.value.model
  runtime_id   = data.multica_runtime.this.id
}

output "agent_ids" {
  description = "Agent UUIDs, keyed like var.agents."
  value       = { for k, a in multica_agent.this : k => a.id }
}
