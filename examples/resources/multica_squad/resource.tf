resource "multica_squad" "dev" {
  name         = "Dev"
  description  = "Builds and reviews the provider."
  instructions = "One issue becomes one pull request."
  handoff_mode = "direct"
  leader_id    = multica_agent.dispatcher.id

  members = [
    { type = "agent", id = multica_agent.builder.id, role = "implementer" },
    { type = "agent", id = multica_agent.critic.id, role = "reviewer" },
  ]
}
