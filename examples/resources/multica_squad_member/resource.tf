resource "multica_squad_member" "reviewer" {
  squad_id    = multica_squad.dev.id
  member_type = "agent"
  member_id   = multica_agent.reviewer.id
  role        = "reviewer"
}
