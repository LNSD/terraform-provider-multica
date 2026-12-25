# Give an agent a skill that another configuration manages.
data "multica_skill" "release_notes" {
  name = "release-notes"
}

data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "writer" {
  name       = "writer"
  runtime_id = data.multica_runtime.laptop.id
  skill_ids  = [data.multica_skill.release_notes.id]
}
