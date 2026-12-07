# Assign an autopilot to a squad managed in the UI.
data "multica_squad" "dev" {
  name = "Dev"
}

resource "multica_autopilot" "triage" {
  title          = "Daily triage"
  assignee_type  = "squad"
  assignee_id    = data.multica_squad.dev.id
  execution_mode = "create_issue"
}
