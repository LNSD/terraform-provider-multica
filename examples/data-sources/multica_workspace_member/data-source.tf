data "multica_workspace_member" "reviewer" {
  email = "reviewer@example.com"
}

resource "multica_project" "provider" {
  title     = "Provider"
  lead_type = "member"
  lead_id   = data.multica_workspace_member.reviewer.user_id
}
