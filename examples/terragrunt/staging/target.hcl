# One target: a workspace on a server. The token comes from MULTICA_TOKEN.
locals {
  server_url = "https://staging.multica.example.com"
  # Replace with your workspace UUID (`multica workspace list`).
  workspace  = "11111111-1111-1111-1111-111111111111"
  runtime    = { name = "staging-runner", runtime_provider = "claude" }
}
