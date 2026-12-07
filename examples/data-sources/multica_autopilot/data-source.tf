data "multica_autopilot" "triage" {
  title = "Daily triage"
}

output "triage_status" {
  value = data.multica_autopilot.triage.status
}
