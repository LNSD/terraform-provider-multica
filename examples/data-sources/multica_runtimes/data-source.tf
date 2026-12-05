data "multica_runtimes" "claude" {
  runtime_provider = "claude"
}

output "claude_runtime_ids" {
  value = [for runtime in data.multica_runtimes.claude.runtimes : runtime.id]
}
