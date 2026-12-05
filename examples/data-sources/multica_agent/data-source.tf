data "multica_agent" "lead" {
  name = "Dev Lead"
}

output "lead_runtime_id" {
  value = data.multica_agent.lead.runtime_id
}
