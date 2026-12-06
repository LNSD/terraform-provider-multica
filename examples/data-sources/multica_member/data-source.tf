data "multica_member" "alice" {
  email = "alice@example.com"
}

resource "multica_project" "website" {
  title     = "Website"
  lead_type = "member"
  lead_id   = data.multica_member.alice.user_id
}
