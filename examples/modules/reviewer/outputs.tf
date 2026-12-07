output "agent_id" {
  description = "UUID of the reviewer agent."
  value       = multica_agent.this.id
}

output "skill_id" {
  description = "UUID of the review skill."
  value       = multica_skill.review.id
}
