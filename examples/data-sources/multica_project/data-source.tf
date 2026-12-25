# File an autopilot's issues in a project managed in the UI.
data "multica_project" "provider" {
  title = "Provider"
}

data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "triager" {
  name       = "Triager"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_autopilot" "triage" {
  title          = "Daily triage"
  project_id     = data.multica_project.provider.id
  assignee_type  = "agent"
  assignee_id    = multica_agent.triager.id
  execution_mode = "create_issue"
}
