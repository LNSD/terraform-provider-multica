resource "multica_autopilot" "triage" {
  title                = "Daily triage"
  description          = "Triage the issues opened since yesterday."
  project_id           = multica_project.provider.id
  assignee_type        = "squad"
  assignee_id          = multica_squad.dev.id
  execution_mode       = "create_issue"
  issue_title_template = "Triage {{date}}"
}
