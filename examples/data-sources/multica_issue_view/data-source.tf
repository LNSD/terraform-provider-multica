data "multica_issue_view" "triage" {
  name = "Triage"
}

output "triage_view_id" {
  value = data.multica_issue_view.triage.id
}
