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

resource "multica_agent" "writer" {
  name       = "writer"
  runtime_id = data.multica_runtime.laptop.id
  skill_ids  = [multica_skill.release_notes.id]
}
