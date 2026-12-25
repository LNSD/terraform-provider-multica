resource "multica_project" "provider" {
  title = "Provider"
}

resource "multica_project_resource" "repo" {
  project_id    = multica_project.provider.id
  resource_type = "github_repo"
  resource_ref = jsonencode({
    url = "https://github.com/LNSD/terraform-provider-multica"
    ref = "main"
  })
  label = "provider"
}
