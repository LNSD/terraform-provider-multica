---
page_title: "Managing several workspaces"
subcategory: ""
description: |-
  Manage several Multica workspaces, or the same setup on staging and production, with provider aliases, modules or Terragrunt.
---

# Managing several workspaces

One provider configuration manages one workspace on one server. To manage several, give each its own provider
configuration and keep the shared definitions in a module. Which layout fits depends on how many workspaces you
have and whether they share state.

## Provider aliases

For a few workspaces in one configuration, declare one provider per workspace and pass it to the resources or
modules that belong there.

```terraform
provider "multica" {
  alias      = "staging"
  server_url = "https://staging.multica.example.com"
  workspace  = "11111111-1111-1111-1111-111111111111"
  token      = var.staging_token
}

provider "multica" {
  alias      = "production"
  server_url = "https://multica.example.com"
  workspace  = "22222222-2222-2222-2222-222222222222"
  token      = var.production_token
}

module "reviewer_staging" {
  source       = "./modules/reviewer"
  providers    = { multica = multica.staging }
  runtime_name = "staging-runner"
  github_token = var.github_token
}

module "reviewer_production" {
  source       = "./modules/reviewer"
  providers    = { multica = multica.production }
  runtime_name = "production-runner"
  github_token = var.github_token
}
```

All workspaces then share one state and one apply: a failure in one blocks the others, and a plan reads every
workspace. That is fine for two or three; beyond that, split the state.

## Modules

Write what the workspaces share as a module, and look up anything that differs between workspaces by name, never
by UUID: a runtime, a member or a skill has a different UUID in every workspace. Data sources such as
`multica_runtime`, `multica_workspace_member` and `multica_skill` find them by name.

This module creates a reviewer agent with its skill and an MCP server from the workspace library. The server
token is [write-only](write-only-secrets), so it never reaches state.

```terraform
```terraform
# A reviewer agent with its skill and an MCP server from the workspace library.
# The server token is write-only, so it never reaches the state.

data "multica_runtime" "this" {
  name = var.runtime_name
}

resource "multica_skill" "review" {
  name        = "${var.name}-review"
  description = "Review a pull request for correctness and readability."
  content     = file("${path.module}/skill/SKILL.md")
}

resource "multica_mcp_server" "github" {
  name = "${var.name}-github"
  config_wo = jsonencode({
    url = "https://api.githubcopilot.com/mcp/"
    headers = {
      Authorization = "Bearer ${var.github_token}"
    }
  })
  config_wo_version = var.github_token_version
}

resource "multica_agent" "this" {
  name         = var.name
  description  = "Reviews pull requests."
  instructions = var.instructions
  runtime_id   = data.multica_runtime.this.id
  skill_ids    = [multica_skill.review.id]
}

resource "multica_agent_mcp_server" "github" {
  agent_id  = multica_agent.this.id
  server_id = multica_mcp_server.github.id
}
```
```

```terraform
```terraform
variable "name" {
  description = "Name of the agent. The skill and the MCP server are named after it."
  type        = string
  default     = "reviewer"
}

variable "instructions" {
  description = "Instructions of the agent."
  type        = string
  default     = "Review the pull request linked from the issue. Use the review skill."
}

variable "runtime_name" {
  description = "Name of the runtime the agent runs on."
  type        = string
}

variable "github_token" {
  description = "GitHub token for the MCP server. Write-only: it is not stored in state or plan."
  type        = string
  sensitive   = true
  ephemeral   = true
}

variable "github_token_version" {
  description = "Increase it when the token changes, so the provider sends it again."
  type        = number
  default     = 1
}
```
```

The module declares `required_providers` and no `provider` block, so the caller chooses the workspace.

## Terragrunt

With one state per workspace, a plan and an apply touch only that workspace, and each can have its own token and
CI job. Terragrunt generates the provider block and the backend for every unit from one definition:

```
root.hcl            provider + state for every unit, from <target>/target.hcl
_shared/            agents.hcl, projects.hcl: shared by every target
modules/            plain modules using multica_* resources
<target>/
  target.hcl        server_url, workspace UUID, runtime name
  agents/           unit: agents, outputs their IDs
  projects/         unit: projects, lead taken from agents via `dependency`
```

`root.hcl` reads the target of the unit and writes its provider block:

```terraform
generate "provider" {
  path      = "provider.tf"
  if_exists = "overwrite_terragrunt"
  contents  = <<-HCL
    provider "multica" {
      server_url = "${local.target.server_url}"
      workspace  = "${local.target.workspace}"
    }
  HCL
}

locals {
  target = read_terragrunt_config(find_in_parent_folders("target.hcl")).locals
}
```

Each target sets only what differs:

```terraform
```terraform
# One target: a workspace on a server. The token comes from MULTICA_TOKEN.
locals {
  server_url = "https://staging.multica.example.com"
  # Replace with your workspace UUID (`multica workspace list`).
  workspace  = "11111111-1111-1111-1111-111111111111"
  runtime    = { name = "staging-runner", runtime_provider = "claude" }
}
```
```

Set `MULTICA_TOKEN` per target, and plan or apply one target at a time:

```shell
cd staging
MULTICA_TOKEN=mul_... terragrunt run --all plan
```

The full example, with the shared definitions, a remote state and a GitHub Actions workflow, is in
[`examples/terragrunt`](https://github.com/LNSD/terraform-provider-multica/tree/main/examples/terragrunt).

Do not let two states manage the same object, and run [one apply at a time](sharing-with-the-ui#one-apply-at-a-time)
per workspace.
