---
page_title: "Keeping secrets out of state"
subcategory: ""
description: |-
  Use the write-only attributes of multica_agent, multica_mcp_server and multica_autopilot_trigger so API keys, tokens and signing secrets never reach the Terraform state.
---

# Keeping secrets out of state

`custom_env` and `mcp_config` on `multica_agent`, and `config` on `multica_mcp_server`, are sensitive: plans hide
them. They are still stored in plain text in the state file. When secrets must not reach state, use the
write-only variants instead:

| Stored attribute | Write-only attribute | Version attribute |
|---|---|---|
| `multica_agent.custom_env` | `custom_env_wo` | `custom_env_wo_version` |
| `multica_agent.mcp_config` | `mcp_config_wo` | `mcp_config_wo_version` |
| `multica_mcp_server.config` | `config_wo` | `config_wo_version` |

`multica_autopilot_trigger.signing_secret_wo`, the HMAC secret of a `webhook` trigger, is write-only with no
stored variant, and its version attribute is `signing_secret_wo_version`. Removing it from the configuration
leaves the secret on the server.

Write-only attributes need Terraform 1.11 or later, or OpenTofu 1.11 or later.

## How they behave

- Terraform sends the value to Multica and records `null` in plan and state.
- Each write-only attribute that has a stored counterpart conflicts with it; set one of the two.
- Terraform cannot compare a value it never stores, so a new secret alone does not show a change. Increase the
  `_wo_version` attribute whenever the value changes, and the provider sends it again.
- The provider does not read write-only values back, so a change made in Multica outside Terraform is not
  detected. Increase the version to write the configured value again. This also avoids reading values that
  Multica masks for callers who are not the agent's owner.
- The whole JSON document of `mcp_config_wo` and `config_wo` is write-only, so its non-secret parts do not show
  in plans either. Multica stores the configuration as one document and has no separate field for its secrets.

## From a variable

Declare the secret as an ephemeral variable, so it is not stored in the plan file either.

```terraform
variable "github_token" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "github_token_version" {
  type    = number
  default = 1
}

resource "multica_agent" "reviewer" {
  name       = "reviewer"
  runtime_id = var.runtime_id

  custom_env_wo = {
    GITHUB_TOKEN = var.github_token
  }
  custom_env_wo_version = var.github_token_version
}
```

Pass it with `TF_VAR_github_token`, and pass a higher `github_token_version` when the token is rotated.

## From Vault

An ephemeral resource reads the secret during the run without saving it. Do not read it with the
`vault_kv_secret_v2` data source: a data source saves what it reads in state. An ephemeral value cannot set a
stored attribute, so the version comes from a variable: raise it when the secret is rotated in Vault.

```terraform
ephemeral "vault_kv_secret_v2" "mcp" {
  mount = "secret"
  name  = "multica/github-mcp"
}

variable "github_mcp_token_version" {
  type    = number
  default = 1
}

resource "multica_mcp_server" "github" {
  name = "github"
  config_wo = jsonencode({
    url     = "https://api.githubcopilot.com/mcp/"
    headers = { Authorization = "Bearer ${ephemeral.vault_kv_secret_v2.mcp.data.token}" }
  })
  config_wo_version = var.github_mcp_token_version
}
```
