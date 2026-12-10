---
page_title: "Sharing a workspace with the UI"
subcategory: ""
description: |-
  What the provider owns in a workspace that people also change in the Multica UI, and how to keep the two from undoing each other's changes.
---

# Sharing a workspace with the UI

A workspace managed with Terraform is usually still used in the Multica UI: people edit an agent's instructions,
add a member to a squad, or bind a skill. Each change outside Terraform shows on the next plan, and applying that
plan undoes it. This guide says what the provider owns, so you can decide which side owns what.

## What the provider owns

- **Objects it creates or imports.** A resource owns its object. An object that no resource names, such as an agent
  created in the UI, is never read or changed.
- **The attributes you set.** On a managed object, every attribute you set is enforced: a change in the UI shows as
  drift and the next apply reverts it.
- **Nothing you leave unset.** An attribute left out of the configuration is not managed: the provider does not
  send it, and what the UI sets stays. This holds for scalars such as `instructions`, `description` and `model`
  as for collections. An explicit empty value (`""`, `[]`, `{}`) clears it.

## Collections

When you set one of these attributes, it is the whole set: an entry added in the UI shows as drift and the next
apply removes it. Leave it unset to let the UI own it.

| Attribute | Left unset | Clears it |
|---|---|---|
| `multica_agent.skill_ids` | The skill bindings are not managed. | `[]` |
| `multica_agent.custom_args` | The arguments are not managed. | `[]` |
| `multica_agent.custom_env` | The variables are not managed and not read. | `{}` |
| `multica_agent.mcp_config` | The MCP configuration is not managed. | `jsonencode(null)` |
| `multica_agent.invocation_targets` | With no `permission_mode` or `visibility`, the allow-list is not managed. | `permission_mode = "private"` |
| `multica_squad.members` | The members are not managed. | `[]` (the leader stays) |
| `multica_skill.files` | With no `source_dir`, the files are not managed. | `{}` |
| `multica_runtime_profile.fixed_args` | The arguments are not managed. | `[]` |

Two resources always own a whole collection, because they exist to manage it:

- `multica_repos` owns every Git repository of the workspace. Declare it once per workspace; a repository added in
  the UI is removed on the next apply.
- `multica_property.options` is required for `select` and `multi_select` properties and lists every option.

To share a single entry rather than a whole collection, use a resource per entry where there is one:
`multica_agent_mcp_server` assigns one library MCP server to an agent and leaves the other assignments alone.
`multica_squad_member` adds one member to a squad and leaves the other members alone; leave `multica_squad.members`
unset on that squad.

## Ignoring changes made in the UI

To let the UI own an attribute, leave it unset. To give it a starting value that people then tune in the UI, set
it, apply once, and remove it from the configuration: from then on Terraform does not manage it.

Do not use `ignore_changes` for this on an optional attribute such as `instructions`. It only hides the drift from
the plan: the provider sends the configured value on every update of the object, so an unrelated change, such as
a rename, silently undoes what was changed in the UI.

## One apply at a time

Run only one apply at a time per workspace. A state lock prevents two applies on the same state, but not two
states on one workspace, or a person editing in the UI between the plan and the apply. Two writers can then
undo each other's changes without either plan showing it. In CI, serialise the applies of a workspace, for
example with a GitHub Actions `concurrency` group per workspace, and apply a saved plan soon after it is made.

Secrets need care of their own: see [Keeping secrets out of state](write-only-secrets).
