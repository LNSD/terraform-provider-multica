data "multica_workspace_member" "alice" {
  email = "alice@example.com"
}

resource "multica_project" "website" {
  title     = "Website"
  lead_type = "member"
  lead_id   = data.multica_workspace_member.alice.user_id
}
