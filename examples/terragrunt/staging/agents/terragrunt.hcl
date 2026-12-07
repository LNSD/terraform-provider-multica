include "root" {
  path = find_in_parent_folders("root.hcl")
}

terraform {
  source = "../../modules/agents"
}

locals {
  shared = read_terragrunt_config(find_in_parent_folders("_shared/agents.hcl")).locals
  target = read_terragrunt_config(find_in_parent_folders("target.hcl")).locals
}

inputs = {
  agents  = local.shared.agents
  runtime = local.target.runtime
}
