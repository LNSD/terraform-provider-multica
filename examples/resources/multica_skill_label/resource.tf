resource "multica_skill" "release_notes" {
  name    = "release-notes"
  content = "Write release notes from merged pull requests."
}

resource "multica_label" "skill_reviewed" {
  resource_type = "skill"
  name          = "reviewed"
  color         = "#22c55e"
}

resource "multica_skill_label" "release_notes_reviewed" {
  skill_id = multica_skill.release_notes.id
  label_id = multica_label.skill_reviewed.id
}
