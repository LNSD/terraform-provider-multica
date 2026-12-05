data "multica_workspace" "current" {}

output "issue_prefix" {
  value = data.multica_workspace.current.issue_prefix
}
