data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "dispatcher" {
  name       = "Dispatcher"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_agent" "reviewer" {
  name       = "Reviewer"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_squad" "dev" {
  name      = "Dev"
  leader_id = multica_agent.dispatcher.id
}

resource "multica_squad_member" "reviewer" {
  squad_id    = multica_squad.dev.id
  member_type = "agent"
  member_id   = multica_agent.reviewer.id
  role        = "reviewer"
}
