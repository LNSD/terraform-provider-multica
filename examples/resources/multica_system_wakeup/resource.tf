resource "multica_system_wakeup" "child_done" {
  rule    = "child_done"
  enabled = true
  instruction = chomp(<<-EOT
    A stage of sub-issues closed. Start the next stage, or wrap up the parent when every sub-issue is closed.
  EOT
  )
}
