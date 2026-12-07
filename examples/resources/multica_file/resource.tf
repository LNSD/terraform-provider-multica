data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_file" "reviewer_avatar" {
  filename       = "reviewer.png"
  content_base64 = filebase64("${path.module}/reviewer.png")
}

resource "multica_agent" "reviewer" {
  name       = "Reviewer"
  runtime_id = data.multica_runtime.laptop.id
  avatar_url = multica_file.reviewer_avatar.url
}
