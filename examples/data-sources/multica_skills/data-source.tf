# Give an agent every skill in the workspace.
data "multica_skills" "all" {}

data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "generalist" {
  name       = "generalist"
  runtime_id = data.multica_runtime.laptop.id
  skill_ids  = data.multica_skills.all.skills[*].id
}
