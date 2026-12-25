data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "triager" {
  name       = "Triager"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_project" "provider" {
  title = "Provider"
}

resource "multica_autopilot" "triage" {
  title                = "Daily triage"
  description          = "Triage the issues opened since yesterday."
  project_id           = multica_project.provider.id
  assignee_type        = "agent"
  assignee_id          = multica_agent.triager.id
  execution_mode       = "create_issue"
  issue_title_template = "Triage {{date}}"
}
