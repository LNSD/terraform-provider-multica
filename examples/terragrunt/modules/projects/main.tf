variable "projects" {
  description = "Projects to manage, keyed by a stable name. `lead` is a key of var.agent_ids."
  type = map(object({
    title = string
    lead  = optional(string)
  }))
}

variable "agent_ids" {
  description = "Agent UUIDs by key, from the agents unit."
  type        = map(string)
}

resource "multica_project" "this" {
  for_each = var.projects

  title     = each.value.title
  lead_type = each.value.lead == null ? null : "agent"
  lead_id   = each.value.lead == null ? null : var.agent_ids[each.value.lead]
}
