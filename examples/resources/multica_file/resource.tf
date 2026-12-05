resource "multica_file" "reviewer_avatar" {
  filename       = "reviewer.png"
  content_base64 = filebase64("${path.module}/reviewer.png")
}

resource "multica_agent" "reviewer" {
  name       = "Reviewer"
  runtime_id = "00000000-0000-0000-0000-000000000000"
  avatar_url = multica_file.reviewer_avatar.url
}
