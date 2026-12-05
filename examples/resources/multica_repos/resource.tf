resource "multica_repos" "workspace" {
  repos = [
    {
      url         = "https://github.com/LNSD/terraform-provider-multica"
      description = "Terraform provider for Multica."
    },
  ]
}
