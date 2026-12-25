# Bind an agent to a runtime by name instead of hard-coding its UUID.
data "multica_runtime" "laptop" {
  name             = "laptop"
  runtime_provider = "claude"
}

resource "multica_agent" "reviewer" {
  name       = "Reviewer"
  runtime_id = data.multica_runtime.laptop.id
}
