resource "multica_project" "provider" {
  title = "Provider"
}

# A shared triage list: urgent and high-priority issues nobody has picked up.
resource "multica_issue_view" "triage" {
  name       = "Triage"
  scope_type = "workspace"
  query = jsonencode({
    statusFilters     = ["backlog", "todo"]
    priorityFilters   = ["urgent", "high"]
    includeNoAssignee = true
  })
  display = jsonencode({
    viewMode = "list"
  })
}

# A board of one project's issues assigned to agents.
resource "multica_issue_view" "agent_board" {
  name          = "Agent board"
  scope_type    = "project"
  scope_id      = multica_project.provider.id
  scope_variant = "agents"
  query         = jsonencode({})
  display = jsonencode({
    viewMode = "board"
  })
}
