data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "dispatcher" {
  name       = "Dispatcher"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_agent" "builder" {
  name       = "Builder"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_agent" "reviewer" {
  name       = "Reviewer"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_squad" "dev" {
  name         = "Dev"
  description  = "Builds and reviews the provider."
  instructions = "One issue becomes one pull request."
  handoff_mode = "direct"
  leader_id    = multica_agent.dispatcher.id

  members = [
    { type = "agent", id = multica_agent.builder.id, role = "implementer" },
    { type = "agent", id = multica_agent.reviewer.id, role = "reviewer" },
  ]
}
