# Before and after

Referenced from [SKILL.md](SKILL.md) section *Before and After*. Same distinction throughout: the
*before* line names what was edited, the *after* line names what changed for the project and for the
people and agents using it. The examples omit the trailer block (`Closes: GAIA-<n>`, `Signed-off-by:`)
that every real commit ends with.

## A whole message, from the user's seat

**An agent deleted in the Multica UI broke every later plan.** The issue showed the HCL, the
`tofu plan` output, and why the output was wrong. The first message was written from the diff anyway:

```
fix(resources): handle 404 in agent Read

Read now checks the response status and removes the resource from state on 404.

- Add `client.IsNotFound` to detect a 404 from the API
- Call `resp.State.RemoveResource` in `agentResource.Read` when the agent is gone
- Add an acceptance test that deletes the agent out of band
```

Every sentence is true, and a reader still cannot say what went wrong for whom. The summary is the
mechanism in the abstract; two bullets name internal functions; one lists the test the diff already
shows. Written from what the issue reported:

```
fix(resources): recreate a multica_agent deleted outside Terraform

With a `multica_agent` deleted in the Multica UI, `tofu plan` failed with `agent not found` and stayed failed, so the only way out was `tofu state rm` by hand.

- Plan to create the agent again, which is what the configuration still asks for
- Report any other read error as before, because only a missing agent is safe to forget
```

The symptom is reproducible from the summary alone, the first bullet is what a plan now shows, and the
unchanged case says why it stayed.

## Titles

**The release shipped a binary the Registry would not accept.**

| | |
|---|---|
| Before | `chore(release): add signs section to .goreleaser.yml` |
| After | `fix(release): publish releases the Terraform Registry can verify` |

The first names a section added to a config file, which the diff shows in one line. The second names
what the project stopped getting wrong for everyone installing the provider.

**The coding rules arrived from an existing setup, deliberately vendored.**

| | |
|---|---|
| Before | `docs(code): copy in 12 code rules` |
| After | `docs(code): hold agents to the Go conventions reviewers already apply` |

Counting files is the diff's job. The second says what agents writing code are now held to.

**The repository gained a CI job running the commit format.**

| | |
|---|---|
| Before | `ci: add commits job to test.yml` |
| After | `ci: refuse a pull request whose commits break the commit format` |

The first describes a file. The second states the new guarantee: the format is a gate, not a
suggestion written in prose.

**The API base URL stopped living in two places.**

| | |
|---|---|
| Before | `refactor(provider): move the default endpoint into the client package` |
| After | `refactor(provider): leave the provider unable to disagree with the client on the endpoint` |

The first is a move. The second is the invalid state the move made unrepresentable, which is the part
worth protecting from a well-meaning future edit.

**A new resource.**

| | |
|---|---|
| Before | `feat(resources): add agent resource with CRUD and import` |
| After | `feat(resources): manage Multica agents as multica_agent` |

The first describes code. The second names what an operator can now declare.

## Bullets

From the commit that taught the client to retry a rate-limited request.

Before:

```
- Add `retryAfter` to `client/http.go`
- Wrap `Do` in a loop with a max of 5 attempts
```

After:

```
- Retry a request the server answered with 429 after the delay it asks for, so an apply over many resources finishes instead of failing halfway
- Give up after five attempts, so a server that never recovers fails the apply in minutes instead of hanging it
```

## Full-message bodies

Keep each summary and bullet on one physical line. Do not hard-wrap the body; there is no body character
limit and GitHub wraps text to fit the display.

```
feat(provider): read the server and token from the multica CLI's environment

Configuring the provider meant repeating the server URL and token already exported for the `multica` CLI, and the two drifted whenever a token was rotated.

- Fall back to `MULTICA_SERVER_URL` and `MULTICA_TOKEN` when the provider block leaves them unset, so one login serves both tools
- Prefer an explicit provider argument over the environment, so a configuration can still target another workspace
```

```
build(nix): reject a bad commit message before it is written

Commit messages were only checked by reviewers, so a wrong scope or an AI trailer reached a pull request before anyone noticed.

- Install the commit-msg hook when the dev shell starts, so nobody has to remember a setup step
- Ship gitlint and pre-commit in the dev shell, so the hook runs the same version as CI
```

```
chore(deps): bump terraform-plugin-framework to 1.15.0
```
