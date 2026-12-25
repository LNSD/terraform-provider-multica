data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "dispatcher" {
  name       = "Dispatcher"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_issue_status" "human_review" {
  name     = "Human review"
  category = "started"
}

resource "multica_squad" "dev" {
  name      = "Dev"
  leader_id = multica_agent.dispatcher.id
}

# Steps are listed in the order Multica stores them: backlog and todo first,
# the workflow's own statuses, then blocked, done and cancelled.
resource "multica_issue_workflow" "delivery" {
  name        = "Delivery"
  description = "Agents build, a person reviews."
  steps = [
    { status_key = "backlog" },
    { status_key = "todo" },
    {
      status_key      = "in_progress"
      handler         = { type = "squad", id = multica_squad.dev.id }
      instructions    = "Implement the issue and open a draft pull request."
      next_status_key = multica_issue_status.human_review.key
    },
    {
      status_key      = multica_issue_status.human_review.key
      handler         = { type = "project_lead" }
      back_status_key = "in_progress"
    },
    { status_key = "blocked" },
    { status_key = "done" },
    { status_key = "cancelled" },
  ]

  # Needed only for a change that leaves out a status issues are on.
  # status_mapping = { in_review = multica_issue_status.human_review.key }
}

resource "multica_project" "provider" {
  title       = "Provider"
  workflow_id = multica_issue_workflow.delivery.id
}
