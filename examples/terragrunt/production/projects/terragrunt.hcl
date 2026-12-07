include "root" {
  path = find_in_parent_folders("root.hcl")
}

terraform {
  source = "../../modules/projects"
}

dependency "agents" {
  config_path = "../agents"

  # Lets `run --all plan` work before the agents unit has been applied.
  mock_outputs                            = { agent_ids = { for k, _ in local.agents : k => "00000000-0000-0000-0000-000000000000" } }
  mock_outputs_allowed_terraform_commands = ["init", "validate", "plan"]
  # On plan, an agent added in the same change has no ID in state yet: fill
  # the missing keys from the mock, keep the real IDs for the rest.
  mock_outputs_merge_strategy_with_state = "deep_map_only"
}

locals {
  shared = read_terragrunt_config(find_in_parent_folders("_shared/projects.hcl")).locals
  agents = read_terragrunt_config(find_in_parent_folders("_shared/agents.hcl")).locals.agents
}

inputs = {
  projects  = local.shared.projects
  agent_ids = dependency.agents.outputs.agent_ids
}
