# AGENTS.md

Instructions for people and coding agents working in this repository.

A coding agent opens a pull request only for a person who asked for it, reviews
it and answers for it. One opened by an agent on its own is closed without
review ([`CONTRIBUTING.md`](CONTRIBUTING.md), "AI Coding Assistants").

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
internal/resources/    one file per resource, e.g. agent.go, plus facet files (agent_permission.go);
                       label_attachment.go holds the two label resources, which share one type
internal/datasources/  one file per data source
                       (file names and order: docs/code/go-packages-files.md)
examples/              HCL used by docs generation and acceptance tests
e2e/                   e2e suite: Testcontainers server, checks through the multica CLI
                       (e2e/multicacli: CLI wrapper; e2e/testlib: shared polling checks)
docs/                  Terraform Registry docs, generated with tfplugindocs; do not edit by hand
docs/__meta__/         lorecraft specs for the agent-facing docs
docs/code/             coding rules, governed by docs/__meta__/code*.md
.agents/skills/        agent skills (.claude/skills links here)
.github/gitlint        commit message rules (custom rules in .github/gitlint_rules/)
```

### Generated and agent-facing docs share `docs/`

tfplugindocs owns `docs/index.md` and the Registry subdirectories
(`resources/`, `data-sources/`, `guides/`, `functions/`, and the other
directories it manages); `go generate ./...` replaces only those. lorecraft
reads only `docs/__meta__/` and the corpora its specs name (`docs/code/`).
`docs/schemas/` holds lorecraft's structure-spec JSON Schema for editors.
Never name a lorecraft corpus after a tfplugindocs directory.

## Development environment

A Nix flake (`flake.nix`) provides the toolchain: Go, gopls, just, GoReleaser,
git-cliff, GnuPG, golangci-lint, the GitHub CLI, OpenTofu for acceptance tests, and gitlint and pre-commit for the Git
hooks. Enter it with `nix develop`, or run
`direnv allow` once to load it automatically. Then use the `just`
recipes (`just` lists them). `lorecraft` (and its short name `lc`) runs a pinned release through
`uvx`. `GOTOOLCHAIN=local` is set, so Go never downloads another toolchain.
`tfplugindocs` stays pinned in `go.mod` and runs through `go generate ./...`.

Write project tasks as `just` recipes in `justfile`, not as files in a
`scripts/` directory; a multi-line task is a shebang recipe. CI calls the
recipes through `nix develop --command just ...`. Three tasks have no recipe:
the `upstream-contract` job calls `go test` on a checked-out Multica release,
the `release` workflow calls GoReleaser, and the `upstream-versions` job calls
`scripts/upstream-versions.sh`, which predates this rule and is still to be moved.

## Coding rules

The coding rules live in `docs/code/`, one rule per document, and are checked
with [lorecraft](https://github.com/LNSD/lorecraft). Find the ones that apply
by their frontmatter:

```sh
grep -m 3 -E '^(description|type|scope):' docs/code/*.md
```

- Run `/code-rules` before writing code, to load the rules that apply. When
  adding or changing a resource, that includes `docs/code/tf-resources.md`
  and `docs/code/tf-apply-safety.md`.
- Run `/code-rules-check` before opening a PR, to check the change against them.
- To add or change a rule, use `/docs-rules`; to change a spec in
  `docs/__meta__/`, use `/docs-rules-creator`. Run `/skills-check` when you
  edit a skill.

The skills are lorecraft's, copied into `.agents/skills/`; update them from
<https://github.com/LNSD/lorecraft/tree/main/skills>.

## Supported Multica versions

The provider supports the three newest Multica release lines, every patch
release included. A release line is a major version; while Multica is below
1.0 it is a minor version (0.12, 0.13, 0.14), because a 0.x minor release
may break the API.

- `internal/client/UPSTREAM_VERSION` is the newest release the client
  targets. `internal/client/MINIMUM_SERVER_VERSION` is the first release of
  the oldest supported line.
- `scripts/upstream-versions.sh` derives the supported releases from that
  policy and fails if `MINIMUM_SERVER_VERSION` is out of step.
- CI (`test` workflow, `upstream-contract` job) checks the client against every supported
  release, and weekly against the newest Multica release.
- To move to a new Multica release: bump `UPSTREAM_VERSION`, fix what the
  contract test reports, then set `MINIMUM_SERVER_VERSION` to what the script
  asks for (support for the oldest line drops). Then update the Supported
  versions section of `templates/index.md.tmpl` and run `go generate ./...`;
  do the same when CI moves to a new Terraform or OpenTofu version.
- Traceability to upstream is recorded with `//upstream:` directives in the
  client source (see `internal/client/doc.go`), checked by the contract test,
  and listed in the generated `internal/client/UPSTREAM.md`. A field that some
  supported release lacked when the client started using it carries
  `//upstream:since <release>`, naming the release that added it, and keeps it
  after that release drops out of support. Code
  using it must cope with a server that does not send it.

## Checks

- Run `just docs-check` (`lorecraft check`) after changing anything under `docs/__meta__/`,
  `docs/code/`, or `.agents/skills/`. CI runs it in the `docs` workflow.
- Run `just go-build`, `just go-vet`, `just lint` and `just test-unit` before
  you finish. `just lint` also fails on unformatted code; `just go-fmt` fixes it.
  Acceptance tests (`TF_ACC=1`) need a running Multica server. CI (`test`
  workflow, `acceptance` job) starts a disposable one with
  `just test-acceptance-server-start`.
- To run acceptance tests locally, start a server of your own. Never point them
  at a server or a fixed port that your run did not start: another run may own it.

  ```sh
  vars="$(just test-acceptance-server-start)" &&
    export $(grep '^MULTICA_' <<< "$vars") &&
    just test-acceptance -count=1 -run TestAccLabel_
  just test-acceptance-server-stop "$MULTICA_TEST_SERVER_RUN"
  ```

  Each start gets its own port, containers, network and database volume, and the
  stop removes only those. Stop the server even when the tests fail. If the
  start fails, it removes what it created and prints no variables.
- `just test-e2e` runs the e2e suite in `e2e/` (build tag `e2e`). It starts its own
  Multica server with Testcontainers, so it needs Docker, and checks the
  server's state through the upstream `multica` CLI, wrapped in
  `e2e/multicacli`. CI runs it in the `test` workflow, `e2e` job.
- Regenerate docs with `just go-generate` after you change a schema. CI fails
  when the result differs from what is committed.
- `just schema-breaking-check` compares the schema with the last release and
  fails on a breaking difference (`docs/code/tf-breaking-changes.md`). CI runs
  it in the `schema` workflow against the pull request's base branch; the `breaking-change` label lets a pull request
  that breaks on purpose pass.

## Releasing

A release is a signed tag. On an up-to-date `main` with a clean working
tree, run `just release X.Y.Z` with the version, read what it prints, then push with the command it
prints, `git push --atomic origin main refs/tags/vX.Y.Z`. The version is
typed, never computed: it is permanent on both registries.

`just release`:

1. Refuses to start unless you are on `main`, it equals `origin/main`, the
   working tree is clean, the version is `X.Y.Z`, the tag `vX.Y.Z` does not
   exist, and the `test` and `docs` workflows are green on that commit.
2. Writes the version's section at the top of `CHANGELOG.md` with
   `just changelog-release X.Y.Z` (git-cliff, `cliff.toml`). Each `feat`,
   `fix` or breaking (`!`) commit since the last tag becomes an entry: the
   summary line of its body, which the `commit` skill writes for the
   provider's user. It fails when there is no such commit.
3. Commits `CHANGELOG.md` as `chore(release): vX.Y.Z` and tags that commit
   `vX.Y.Z`, both signed with your Git signing key. It pushes nothing; to
   start over, `git tag -d vX.Y.Z && git reset --hard origin/main`.

The atomic push lands the commit and the tag together, or neither if `main`
moved meanwhile. The tag push starts the `release` workflow, which:

1. Checks the tag is annotated, signed with a key GitHub verifies for the
   tagger, and on `main`; that its commit changes only `CHANGELOG.md`; and
   that `test` and `docs` passed on the commit before it.
2. Takes the tag's section of `CHANGELOG.md` as the release notes, then
   GoReleaser builds the archives for every platform, writes the `SHA256SUMS`
   file and the registry manifest, signs the checksums with the release key
   (`GPG_PRIVATE_KEY`, RSA, as the Terraform Registry requires), and
   publishes a GitHub Release. If only this job fails, re-run it alone.

Run `just changelog-release X.Y.Z` locally to see what a release would
publish; it changes only `CHANGELOG.md` and commits nothing.

A section is written by hand only when a release needs more than its commit
summaries, for example upgrade notes: put it at the top as
`## X.Y.Z (Unreleased)`, and `just release` only replaces `Unreleased` with
the date.

Afterwards: check the GitHub Release has every archive, the `SHA256SUMS`
file and its `.sig`; check the version appears on the Terraform Registry and
the OpenTofu Registry, and that their docs render.

A wrong entry is corrected after the release, in `CHANGELOG.md` by a pull
request and in the GitHub Release notes. The archives and the version on the
registries never change.

Check the GoReleaser configuration locally with `goreleaser check` and
`goreleaser release --snapshot --clean --skip=sign,publish`.

## Work tracking

- Work is planned and tracked in Multica (workspace `Gaia`, project
  `terraform-provider-multica`), not in GitHub issues. Use the `multica` CLI
  to read and update issues.

## Git

- Write commit messages with the `commit` skill (`.agents/skills/commit/`). It
  holds the format, the scopes, and the gates a message must pass.
- Format: Conventional Commits, `type(scope): description`, title at most 72
  characters, no `(#N)` PR number. Types: `feat`, `fix`, `refactor`, `docs`,
  `test`, `build`, `ci`, `chore`. Scopes are a fixed list in the skill
  (`provider`, `client`, `resources`, `datasources`, `nix`, `ci`, ...).
- A body, when there is one, is a one-line summary, optionally followed by 2 to
  5 one-line `- ` bullets.
- Sign off every commit (`git commit -s`).
- Do not add AI attribution to commits or PRs.
- Never write a Multica issue key (`GAIA-<n>`) in a commit message, PR title
  or PR description.

### Commit hooks

gitlint (`.github/gitlint`, custom rules in `.github/gitlint_rules/`) checks
every commit message. Entering the dev shell (`nix develop` or `direnv allow`)
installs the Git hooks from `.github/pre-commit-config.yaml`:

- `commit-msg`: gitlint rejects a message that breaks the format.
- `pre-push`: `just go-fmt-check`, `just go-vet` and `just lint` on Go changes.

Related `just` recipes (`just` lists them all):

- `just git-hooks-install` / `just git-hooks-remove`: install or remove the hooks.
- `just git-hooks-run`: run every hook over every file.
- `just git-commit-msg-check origin/main..HEAD`: lint the messages in a range.

CI runs `just git-commit-msg-check` over a pull request's commits (the `commits`
workflow, job `fmt-check`, in `.github/workflows/commits.yml`). The job is skipped for
Renovate's pull requests (a `renovate/*` branch opened by `renovate[bot]`):
Renovate writes its own messages, and a skipped job passes the required check.
