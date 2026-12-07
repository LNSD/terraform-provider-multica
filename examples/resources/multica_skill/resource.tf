data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_skill" "release_notes" {
  name        = "release-notes"
  description = "Write release notes from merged pull requests."
  content     = file("${path.module}/skills/release-notes/SKILL.md")

  files = {
    "templates/notes.md" = file("${path.module}/skills/release-notes/templates/notes.md")
  }
}

# For a skill with scripts or reference documents, read them from its
# directory: the plan then shows which file changed as a hash, not its text.
resource "multica_skill" "triage" {
  name       = "triage"
  content    = file("${path.module}/skills/triage/SKILL.md")
  source_dir = "${path.module}/skills/triage"
}

resource "multica_agent" "writer" {
  name       = "writer"
  runtime_id = data.multica_runtime.laptop.id
  skill_ids  = [multica_skill.release_notes.id]
}
