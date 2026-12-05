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
docs/                  Terraform Registry docs, generated with tfplugindocs; do not edit by hand
docs/__meta__/         lorecraft specs for the agent-facing docs
docs/code/             coding rules, governed by docs/__meta__/code*.md
.agents/skills/        agent skills (.claude/skills links here)
```

### Generated and agent-facing docs share `docs/`

tfplugindocs owns `docs/index.md` and the Registry subdirectories
(`resources/`, `data-sources/`, `guides/`, `functions/`, and the other
directories it manages); `go generate ./...` replaces only those. lorecraft
reads only `docs/__meta__/` and the corpora its specs name (`docs/code/`).
`docs/schemas/` holds lorecraft's structure-spec JSON Schema for editors.
Never name a lorecraft corpus after a tfplugindocs directory.

## Development environment

A Nix flake (`flake.nix`) provides the toolchain: Go, gopls, make, GoReleaser,
GnuPG, and OpenTofu for acceptance tests. Enter it with `nix develop`, or run
`direnv allow` once to load it automatically. Then use the usual `make`
targets. `lorecraft` (and its short name `lc`) runs a pinned release through
`uvx`. `GOTOOLCHAIN=local` is set, so Go never downloads another toolchain.
`tfplugindocs` stays pinned in `go.mod` and runs through `go generate ./...`.

## Coding rules

The coding rules live in `docs/code/`, one rule per document, and are checked
with [lorecraft](https://github.com/LNSD/lorecraft). Find the ones that apply
by their frontmatter:

```sh
grep -m 3 -E '^(description|type|scope):' docs/code/*.md
```

- Run `/code-rules` before writing code, to load the rules that apply.
- Run `/code-rules-check` before opening a PR, to check the change against them.
- To add or change a rule, use `/docs-rules`; to change a spec in
  `docs/__meta__/`, use `/docs-rules-creator`. Run `/skills-check` when you
  edit a skill.

The skills are lorecraft's, copied into `.agents/skills/`; update them from
<https://github.com/LNSD/lorecraft/tree/main/skills>.

## Checks

- Run `lorecraft check` (or `lc check`) after changing anything under `docs/__meta__/`,
  `docs/code/`, or `.agents/skills/`. CI runs it in the Docs workflow.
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
