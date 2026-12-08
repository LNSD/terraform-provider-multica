resource "multica_workspace_settings" "workspace" {
  name         = "Gaia"
  description  = "Infrastructure and tooling."
  context      = file("${path.module}/context.md")
  issue_prefix = "GAIA"

  # Keys of the workspace's settings document. One left out keeps the value
  # set in the UI.
  co_authored_by_enabled = false
  pr_merge_status        = "in_review"
}
