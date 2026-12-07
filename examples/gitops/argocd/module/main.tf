# The module the Workspace runs. Provider settings come from the
# ProviderConfig (see providerconfig.yaml); the token from MULTICA_TOKEN.
variable "runtime" {
  type        = string
  description = "Name of the Multica runtime the agents run on."
}

data "multica_runtime" "this" {
  name = var.runtime
}

resource "multica_agent" "reviewer" {
  name        = "Reviewer"
  description = "Reviews pull requests."
  runtime_id  = data.multica_runtime.this.id
}
