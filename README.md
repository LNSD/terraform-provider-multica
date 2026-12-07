<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg" />
  <img src="docs/assets/logo-light.svg" alt="terraform-provider-multica" width="120" />
</picture>

# terraform-provider-multica

[Report Bug](https://github.com/lnsd/terraform-provider-multica/issues/new?labels=bug) · [Request Feature](https://github.com/lnsd/terraform-provider-multica/issues/new?labels=enhancement)

[![Tests](https://img.shields.io/github/actions/workflow/status/lnsd/terraform-provider-multica/test.yml?branch=main&label=tests)](https://github.com/lnsd/terraform-provider-multica/actions/workflows/test.yml)

</div>

A Terraform / OpenTofu provider that manages a [Multica](https://github.com/multica-ai/multica)
workspace as code: agents, skills, squads, autopilots, projects, labels, and workflows.

This is a community project and is not affiliated with Multica.

## Usage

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
  workspace  = "my-workspace"
  # token is read from MULTICA_TOKEN.
}

data "multica_runtime" "laptop" {
  name = "laptop"
}

resource "multica_agent" "reviewer" {
  name         = "Reviewer"
  instructions = "Review the pull request and report correctness bugs."
  runtime_id   = data.multica_runtime.laptop.id
}
```

The documentation is on the [Terraform Registry](https://registry.terraform.io/providers/LNSD/multica/latest/docs)
and the [OpenTofu Registry](https://search.opentofu.org/provider/lnsd/multica/latest). Changes are listed in
[CHANGELOG.md](CHANGELOG.md).

The supported Multica, Terraform and OpenTofu versions are listed on the
[Registry index page](https://registry.terraform.io/providers/LNSD/multica/latest/docs#supported-versions).

## Development

[AGENTS.md](AGENTS.md) describes the toolchain (a Nix flake and `just` recipes), how to build and test, and how to
release. [CONTRIBUTING.md](CONTRIBUTING.md) says what a pull request needs before review.

## License

Licensed under either of [Apache License 2.0](LICENSE-APACHE) or [MIT license](LICENSE-MIT), at your option
(SPDX: `MIT OR Apache-2.0`).
