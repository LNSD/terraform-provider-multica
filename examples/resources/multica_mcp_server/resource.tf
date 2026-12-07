resource "multica_mcp_server" "docs" {
  name = "docs"
  config = jsonencode({
    url = "https://docs.example.com/mcp"
    headers = {
      Authorization = "Bearer ${var.docs_token}"
    }
  })
}
