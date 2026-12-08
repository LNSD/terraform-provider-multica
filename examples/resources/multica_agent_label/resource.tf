resource "multica_label" "agent_reviewed" {
  resource_type = "agent"
  name          = "reviewed"
  color         = "#22c55e"
}

resource "multica_agent_label" "reviewer_reviewed" {
  agent_id = multica_agent.reviewer.id
  label_id = multica_label.agent_reviewed.id
}
