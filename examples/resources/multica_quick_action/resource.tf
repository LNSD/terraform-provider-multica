data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "reviewer" {
  name       = "Reviewer"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_agent" "dispatcher" {
  name       = "Dispatcher"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_squad" "dev" {
  name      = "Dev"
  leader_id = multica_agent.dispatcher.id
}

# A button on every issue that asks the reviewer agent for a review. A public
# action needs an assignee every member may invoke.
resource "multica_quick_action" "review" {
  name          = "Review"
  description   = "Ask the reviewer for a correctness review"
  assignee_type = "agent"
  assignee_id   = multica_agent.reviewer.id
  prompt        = <<-EOT
    Review the pull request linked to this issue and report correctness bugs.
    Answer with APPROVE or CHANGES.
  EOT
}

# A private action, shown only to the user of the provider's token.
resource "multica_quick_action" "triage" {
  name          = "Triage"
  assignee_type = "squad"
  assignee_id   = multica_squad.dev.id
  visibility    = "private"
  prompt        = "Triage this issue: set its priority and pick an owner."
}
