resource "multica_issue_status" "human_review" {
  name        = "Human review"
  category    = "started"
  description = "Waiting for a person to review the agent's work."
  color       = "#a855f7"
  icon        = "half"
}
