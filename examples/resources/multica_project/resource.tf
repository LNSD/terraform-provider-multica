data "multica_workspace_member" "reviewer" {
  email = "reviewer@example.com"
}

resource "multica_project" "provider" {
  title       = "Provider"
  description = "Manage the workspace as code."
  icon        = "🧱"
  status      = "in_progress"
  priority    = "high"
  start_date  = "2026-12-01"
  due_date    = "2027-01-31"

  # Only its members see a private project. The token's user is a member
  # without being listed.
  visibility = "private"
  member_ids = [data.multica_workspace_member.reviewer.user_id]
}
