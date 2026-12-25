# Terragrunt: several Multica targets from one definition

Each target (a workspace on a server) is a directory with a `target.hcl` and
one Terragrunt unit per domain. The definitions live once in `_shared/`, and
`root.hcl` generates the provider block and a separate state for every unit.

```
root.hcl            provider + state for every unit, from <target>/target.hcl
_shared/            agents.hcl, projects.hcl: shared by every target
modules/            plain modules using multica_* resources
<target>/
  target.hcl        server_url, workspace UUID, runtime name
  agents/           unit: agents, outputs their IDs
  projects/         unit: projects, lead taken from agents via `dependency`
ci/multica.yml      GitHub Actions: `run --all plan` on PR, `apply` on merge
```

Per-target values come from `target.hcl` and name-based data sources
(`multica_runtime`), never from hard-coded UUIDs. The token is read from
`MULTICA_TOKEN`; CI sets it from a secret per target.

```sh
cd staging
MULTICA_TOKEN=mul_... terragrunt run --all plan
```

To adopt objects that already exist, import them into the unit that owns them:

```sh
cd staging/agents
terragrunt import 'multica_agent.this["reviewer"]' <agent-uuid>
```

State is a local file under `.state/` by default. Set `TG_STATE_BUCKET` (and
`TG_STATE_ENDPOINT` for an S3-compatible server) to keep it in S3; CI needs
this, because each run starts on a fresh runner.

The provider is not published to the Terraform Registry or the OpenTofu
Registry yet. Until it is, install a build through a `filesystem_mirror` in
your CLI configuration (`TF_CLI_CONFIG_FILE`); `ci/multica.yml` shows how.
