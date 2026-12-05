# AGENTS.md

Instructions for coding agents working in this repository.

## Project

`terraform-provider-multica` is a Terraform / OpenTofu provider that manages a
[Multica](https://github.com/multica-ai/multica) workspace as code: agents,
skills, squads, autopilots, projects, labels, and workflows.

It is a community project and is not affiliated with Multica.

The design follows Anthropic's Terraform provider for the Claude platform
(<https://platform.claude.com/docs/en/cli-sdks-libraries/sdks/terraform>):
one resource per API object, with data sources for read-only lookups.

## Stack

- Go, using the [Terraform Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework).
  Do not use the legacy SDKv2.
- Multica REST API (`/api/...`). Use the `multica` CLI source and
  `CLI_AND_DAEMON.md` in the upstream repo as the API reference.
- Registry address: `LNSD/multica`. Resource prefix: `multica_`.

## Layout (target)

```
main.go
internal/provider/     provider configuration and registration
internal/client/       hand-written Multica API client
internal/resources/    one file per resource, e.g. agent.go
internal/datasources/  one file per data source
examples/              HCL used by docs generation and acceptance tests
docs/                  generated with tfplugindocs; do not edit by hand
```

## Development environment

A Nix flake (`flake.nix`) provides the toolchain: Go, gopls, make, GoReleaser,
GnuPG, and OpenTofu for acceptance tests. Enter it with `nix develop`, or run
`direnv allow` once to load it automatically. Then use the usual `make`
targets. `GOTOOLCHAIN=local` is set, so Go never downloads another toolchain.
`tfplugindocs` stays pinned in `go.mod` and runs through `go generate ./...`.

## Provider configuration

- `server_url`, falling back to `MULTICA_SERVER_URL`.
- `token`, a personal access token (`mul_...`), falling back to `MULTICA_TOKEN`.
  Mark it `Sensitive`.
- `workspace`, falling back to `MULTICA_WORKSPACE`.

## Rules

- Readability over cleverness. Write code that someone new to the design can
  follow from top to bottom.
- Every resource implements import (`ImportState`) and handles drift: when
  `Read` gets a 404, remove the resource from state.
- Model Multica's "set" endpoints that replace everything (for example agent
  skill bindings and the env map) as full-state attributes. Never merge.
- Mark secrets (env values, MCP config, tokens) `Sensitive` and never log them.
- Run `go build ./...`, `go vet ./...`, and `go test ./...` before you finish.
  Acceptance tests (`TF_ACC=1`) need a running Multica server.
- Regenerate docs with `go generate ./...` after you change a schema.

## Work tracking

- Work is planned and tracked in Multica (workspace `Gaia`, project
  `terraform-provider-multica`), not in GitHub issues. Use the `multica` CLI
  to read and update issues.

## Git

- Use Conventional Commits, scoped by package (for example `feat(resources): add multica_agent`).
- Sign off every commit (`git commit -s`).
- Do not add AI attribution to commits or PRs.
