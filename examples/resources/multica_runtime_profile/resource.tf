data "multica_runtime" "laptop" {
  name = "Claude (laptop)"
}

resource "multica_runtime_profile" "claude_sandboxed" {
  display_name = "Claude (sandboxed)"
  runtime_type = "claude"
  command_name = "claude-sandbox"
  daemon_id    = data.multica_runtime.laptop.daemon_id
  description  = "Claude Code inside the sandbox wrapper."
  fixed_args   = ["--sandbox"]
}
