data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "triager" {
  name       = "Triager"
  runtime_id = data.multica_runtime.laptop.id
}

resource "multica_autopilot" "triage" {
  title          = "Daily triage"
  assignee_type  = "agent"
  assignee_id    = multica_agent.triager.id
  execution_mode = "create_issue"
}

# Run the autopilot every weekday morning.
resource "multica_autopilot_trigger" "weekdays" {
  autopilot_id    = multica_autopilot.triage.id
  kind            = "schedule"
  cron_expression = "0 9 * * 1-5"
  timezone        = "Europe/Madrid"
  label           = "Weekday mornings"
}

# Run it when a pull request is opened on GitHub.
resource "multica_autopilot_trigger" "pull_requests" {
  autopilot_id  = multica_autopilot.triage.id
  kind          = "webhook"
  provider_name = "github"
  event_filters = [
    { event = "pull_request", actions = ["opened", "reopened"] },
  ]
}

# The URL to set in the GitHub webhook. It holds the trigger's token.
output "pull_requests_webhook_url" {
  value     = multica_autopilot_trigger.pull_requests.webhook_url
  sensitive = true
}

# Sign GitHub's deliveries: one generated secret, given to both sides.
resource "random_password" "webhook_secret" {
  length  = 32
  special = false
}

resource "multica_autopilot_trigger" "pushes" {
  autopilot_id  = multica_autopilot.triage.id
  kind          = "webhook"
  provider_name = "github"

  signing_secret_wo         = random_password.webhook_secret.result
  signing_secret_wo_version = 1 # bump when the secret changes
}

resource "github_repository_webhook" "pushes" {
  repository = "example"
  events     = ["push"]

  configuration {
    url          = multica_autopilot_trigger.pushes.webhook_url
    content_type = "json"
    secret       = random_password.webhook_secret.result
  }
}
