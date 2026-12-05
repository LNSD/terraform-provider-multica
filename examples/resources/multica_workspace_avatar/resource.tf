resource "multica_file" "logo" {
  filename       = "logo.png"
  content_base64 = filebase64("${path.module}/logo.png")
}

resource "multica_workspace_avatar" "workspace" {
  avatar_url = multica_file.logo.url
}
