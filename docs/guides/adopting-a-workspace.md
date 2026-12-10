---
page_title: "Adopting an existing workspace"
subcategory: ""
description: |-
  Bring the agents, skills and other objects of a workspace you already use under Terraform, ending with a plan that changes nothing.
---

# Adopting an existing workspace

A workspace set up in the Multica UI already holds agents, skills, squads and projects. Adopting it means writing
configuration that matches those objects, importing them into state, and checking that the first plan is empty.
An empty plan proves that the configuration describes the workspace as it is, so the next apply changes only what
you change.

There are two paths:

- **Terraform 1.14 or later**: `terraform query` finds the objects and writes their configuration and import blocks.
- **OpenTofu, or Terraform before 1.14**: write the configuration yourself and import each object with an `import`
  block. OpenTofu has no `terraform query`.

## Configure the provider

```terraform
terraform {
  required_providers {
    multica = {
      source = "LNSD/multica"
    }
  }
}

provider "multica" {
  server_url = "https://multica.example.com"
  workspace  = "11111111-1111-1111-1111-111111111111" # workspace UUID
  # token is read from MULTICA_TOKEN.
}
```

`server_url`, `workspace` and `token` fall back to `MULTICA_SERVER_URL`, `MULTICA_WORKSPACE` and `MULTICA_TOKEN`.

## With `terraform query` (Terraform 1.14 or later)

Every resource type that lists its objects has a list resource of the same name. Declare the ones you want in a
`.tfquery.hcl` file next to your configuration. `include_resource = true` returns each object's state, which
`-generate-config-out` needs to write its configuration.

```terraform
# adopt.tfquery.hcl
list "multica_agent" "all" {
  provider         = multica
  include_resource = true
}

list "multica_skill" "all" {
  provider         = multica
  include_resource = true
}

list "multica_squad" "all" {
  provider         = multica
  include_resource = true
}
```

Then run:

```shell
terraform init
terraform query                                    # lists what was found
terraform query -generate-config-out=generated.tf  # writes resource and import blocks
```

`generated.tf` holds a `resource` block and an `import` block (by identity) for each object found. Archived agents,
autopilots, squads, properties and issue statuses, built-in issue statuses and the Default issue workflow are not
listed.

Sensitive values are not written into the generated configuration. Set them by hand, or move them to
[write-only attributes](write-only-secrets) so they stay out of state.

Read `generated.tf` before you apply it:

- Rename the resources to names that mean something to you, and replace UUIDs that point at other managed objects
  with references (`skill_ids = [multica_skill.review.id]`).
- Remove attributes you do not want to manage. An attribute you leave out is not managed; see
  [Sharing a workspace with the UI](sharing-with-the-ui).

`multica_repos`, `multica_workspace_settings`, `multica_workspace_avatar`, `multica_system_wakeup` and
`multica_file` have no list resource; import them as below.

## With `import` blocks (OpenTofu, or any version)

Write the resource as it is in the workspace, and an `import` block naming its import ID, for most resources its
UUID (each resource page gives its import ID). The UUID is in the Multica UI,
or in the output of the `multica` CLI (`multica agent list --output json`).

```terraform
import {
  to = multica_agent.reviewer
  id = "00000000-0000-0000-0000-000000000000"
}

resource "multica_agent" "reviewer" {
  name       = "reviewer"
  runtime_id = data.multica_runtime.laptop.id
}
```

You do not have to write the resource block yourself: `terraform plan -generate-config-out=generated.tf` (or
`tofu plan -generate-config-out=generated.tf`) writes the configuration of each `import` block whose resource is
not declared yet.

Terraform 1.12 and later also accept the import by identity, which is what `terraform query` writes:

```terraform
import {
  to = multica_agent.reviewer
  identity = {
    id = "00000000-0000-0000-0000-000000000000"
  }
}
```


## Reach an empty plan

```shell
terraform plan
```

The goal is `Plan: N to import, 0 to add, 0 to change, 0 to destroy`; after the apply, `terraform plan` shows
`No changes.`. If the plan shows an update, the configuration differs from the workspace: change the
configuration to match, not the workspace. Then apply, which only records the objects in state, and remove the
`import` blocks or keep them as a record; they have no effect once the objects are in state.
