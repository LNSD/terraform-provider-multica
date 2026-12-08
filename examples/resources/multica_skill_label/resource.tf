resource "multica_label" "skill_reviewed" {
  resource_type = "skill"
  name          = "reviewed"
  color         = "#22c55e"
}

resource "multica_skill_label" "reviewer_reviewed" {
  skill_id = multica_skill.reviewer.id
  label_id = multica_label.skill_reviewed.id
}
