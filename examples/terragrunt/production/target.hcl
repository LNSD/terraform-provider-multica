# One target: a workspace on a server. The token comes from MULTICA_TOKEN.
locals {
  server_url = "https://multica.example.com"
  # Replace with your workspace UUID (`multica workspace list`).
  workspace  = "22222222-2222-2222-2222-222222222222"
  runtime    = { name = "prod-runner", runtime_provider = "claude" }
}
