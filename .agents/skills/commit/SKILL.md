---
name: commit
description: Write and validate conventional commit messages for terraform-provider-multica that record a change's intent and what it changes for the people and agents using the provider, rather than its diff. Use when the user says "commit", "git commit", "/commit", asks for help with a commit message, or requests to amend a commit. Researches the intent first — the conversation, the Multica issue the work closes, the series it belongs to — then applies a mechanical gate that rejects titles and bullets narrating the code, enforces package- and area-based scoping, and forbids AI attribution.
allowed-tools: Bash(git status *) Bash(git diff *) Bash(git log *) Bash(git show *) Bash(git commit *) Bash(just git-commit-msg-check *) Bash(gh pr view *)
---

# Git Commit Messages

This skill is the repository-local one. A user-level skill named `commit` may also exist in your
environment; this file wins for commits in this repository.

Do not create a commit unless the user asks for one.

## The One Rule

**The title and the body state the intent of the change and what it does for the people and agents
using the provider. Not the code that changed.**

Everything below is machinery for that one rule. Whoever reads this message already has the diff: they
can see every line that moved, every file added, every symbol renamed. What the diff cannot show is
why the change exists, what someone writing HCL against the provider or working in the repository now
experiences differently, and which constraint forced this shape instead of a simpler one. Supplying
those three things is the message's entire job.

A reader six months out is the one being written for. They have the diff and they lack the intent, and
nobody is left to ask.

### The failure mode: the narrated diff

A **narrated diff** is a commit message that walks the changed files in order and reports what happened
to each one. It is what anyone writes, person or agent, by reading `git diff` top to bottom and
paraphrasing. It is fluent, accurate, and worthless.

Narrated:

```
fix(resources): add UseStateForUnknown to agent id attribute

Add a plan modifier to the `id` attribute in agent.go.

- Import the planmodifier and stringplanmodifier packages
- Add `stringplanmodifier.UseStateForUnknown()` to `id`
```

Intent:

```
fix(resources): stop every plan showing a multica_agent id as unknown

After any change to a `multica_agent`, `tofu plan` reported `id` as `(known after apply)`, so every dependent resource planned a replacement it did not need.

- Keep the agent's id from state across updates, because the Multica API never changes it after creation
- Leave create untouched; a new agent still gets its id from the server on apply
```

Same diff. The second one tells a reader what a user of the provider no longer sees, and why the fix is
shaped the way it is.

Mechanism is not banned. When the mechanism **is** the point, a move that breaks an import cycle, a
rename that removes a class of caller mistakes, a pin that makes CI reproducible, name it and then say
what it buys. "Move X to Y" fails; "move X to Y so Z stops importing the world" passes.

## Research Before Drafting

**A message written from the diff alone can only narrate it.** The intent lives outside the diff, so
gather it before writing a word. Read what exists, in this order:

1. **The conversation.** What the user asked for, the problem they described, and the decisions settled
   while the work was done. A choice between two shapes made there is body material.
2. **The issue the work closes.** Work is tracked in Multica, not GitHub issues; the conversation or the
   branch names the issue, and `multica issue get <key>` gives the goal and the acceptance criteria. A
   reported symptom, often an HCL snippet and its wrong plan, is usually the summary's first sentence.
3. **The series the change belongs to.** `git log origin/main..HEAD` and the recent `main` history show
   the rule an earlier commit settled, which this one extends or corrects. Say which.
4. **The user-facing documents the change edits.** The schema descriptions and the examples under
   `examples/` state the behaviour in the provider's own words; borrow them.

Then answer three questions, one sentence each, before drafting:

- **Before:** what did someone writing HCL, running `tofu plan`/`apply`, or working in this repository
  see? The configuration, what it did, why that was wrong or missing.
- **After:** the same situation, its new outcome.
- **Unchanged:** the neighbouring behaviour a reader might assume moved too, and why it did not.

Those three sentences are the summary and the bullets; the code is how they came true. If the research
turns up no intent, with no issue, no conversation and no series, ask the user for it rather than
inventing one.

## The User's Seat

Write from the seat of whoever the change reaches: an operator managing a Multica workspace in HCL, a
contributor running `just` recipes, an agent following a skill. Their vocabulary is the message's
vocabulary.

- **Visible names are fine; internal names are not the story.** A resource or data source name such as
  `multica_agent`, an attribute, a provider argument, an environment variable, a diagnostic's text, a
  `just` recipe: the user sees these, so they make a bullet concrete. A Go function, type, package or
  test file the user never sees belongs in the message only when the mechanism is the point, and then
  with what it buys.
- **Concrete over abstract.** A summary is right when a reader who never saw the issue could reproduce
  the old behaviour from it. "Plan output was noisy" is true and opaque; "every plan after an update
  showed `id` as `(known after apply)`" is the same defect, stated so it can be checked.
- **Do not inventory the change.** "Update the examples" and "add acceptance tests" are in the diff.
  Name a document only for the promise it now makes to its reader.

## The Draft Gate

Run every draft through these three checks before committing. They are mechanical: each one has an
answer that does not depend on taste, and a line that fails any of them is rewritten, not defended.

### Gate 1: the transplant test (title)

Take the title. Replace this repository's nouns with nouns from a completely unrelated project: a
different language, a different domain. Read it back.

**If it is still a true, sensible, commit-worthy sentence over there, it describes an edit, not an
intent.** Edits transplant because every project extracts helpers, adds keys and renames symbols.
Intent does not transplant, because what a change does to *this* project is specific to what this
project is for.

- `refactor(client): extract doRequest into a helper` transplants to `extract sendRequest into a
  helper`, still sensible anywhere. **Fail.**
- `fix(resources): stop every plan showing a multica_agent id as unknown` does not transplant: only a
  provider with that resource can stop. **Pass.**

### Gate 2: the so-what test (every bullet)

Read each bullet, then append the words *so what?*

**If answering requires information the bullet does not contain, the bullet has failed.** Either fold
the answer into it or delete it. A bullet is one consequence with its reason attached, not a line from
an edit log.

- "Moved the request retry into `retry.go`. *So what?*" needs an answer the bullet does not give.
  **Fail.**
- "Retry a request the server answered with 429, after the delay it asks for, so an apply over many
  resources finishes instead of failing halfway." **Pass.**

### Gate 3: the object test (title and every bullet)

Find the grammatical object of the main clause, and the grammatical subject too. Ask what kind of thing
each is.

**If it is an internal path, a filename, a function, a type, a config key, a heading, a section, or a
count of files, the line has failed**, however well it reads. The object must be a behaviour, a
guarantee, a constraint, a defect, or something a person or an agent using the provider or the
repository now experiences differently. A resource name, an attribute or a `just` recipe passes when
the line says what it now does for them.

| Object or subject in the draft | Verdict |
|---|---|
| `agent.go`, `doRequest`, `flake.nix`, `## Checks` | Fail |
| six jobs, 17 files, three call sites | Fail |
| what a plan shows, what an import accepts, what CI refuses to merge | Pass |
| what `multica_agent` does when the agent was deleted outside Terraform | Pass |

A closed list of verbs almost always drags an artifact into the object slot: *add*, *remove*, *move*,
*rename*, *extract*, *split*, *update*, *refactor*, *rewrite*, *create*, *change*. Seeing one is not
itself a failure, but it is the signal to run Gate 3 on that line deliberately.

### Worked example

Draft: `refactor(client): extract decodeError into a helper and update three call sites`

1. Transplant: `extract parseError into a helper and update three call sites` is a fine sentence in
   any repository. Fail.
2. Object: `decodeError`, a symbol, and `three call sites`, a count. Fail.

So ask what the provider does differently now. Every API call decodes an error body the same way, so a
failed request reports the server's message once, in one shape, instead of a different text depending
on which resource made the call.

Rewrite: `refactor(client): give every failed API call the server's own message`

1. Transplant: swap the nouns and there is no sentence left. Pass.
2. Object: "the server's own message" on a failed call, a behaviour. Pass.

### The construction aid

When a title will not come, write this sentence and then compress it:

> Before this commit the provider *X*; after it the provider *Y*.

If *X* and *Y* differ only in the shape of the code, the change is a refactor, and the title names what
the new shape makes true rather than what was reshaped.

## Format

**Tense**: imperative mood: "Add", "Fix", "Stop", "Restrict", "Gate", "Drop".

### Template

```
{{type}}({{scope}}): {{description}}
                                      ← blank line
{{summary}}
                                      ← blank line
- {{detail}}
- {{detail}}
- {{detail}}
                                      ← blank line
Closes: GAIA-{{n}}                    ← the Multica issue, always (or Link:)
Signed-off-by: ...                    ← added by `git commit -s`
```

| Placeholder       | Description                                               | Constraint      |
|-------------------|-----------------------------------------------------------|-----------------|
| `{{type}}`        | Commit type, chosen from the consequence                  | See Title       |
| `{{scope}}`       | Principal package or area                                 | See Scope Rules |
| `{{description}}` | The effect on the project, imperative                     | Title ≤72 chars |
| `{{summary}}`     | Why the change exists and what is different now           | One line, no character limit |
| `{{detail}}`      | One behavioural, architectural or policy consequence      | 2-5 bullets, one line each |

### Title

**Format**: `type(scope): description`, or `type(scope)!: description` for a [breaking change](#summary)

**Types**: `feat`, `fix`, `refactor`, `docs`, `test`, `build`, `ci`, `chore`

**The type is mandatory.** A bare `scope: description` is not this format.

**Scope**: the principal package or area the change belongs to (see [Scope Rules](#scope-rules)).

**The description states the effect on the provider or the project**, not the mechanism, not the file
touched, not the refactor's name. Someone scanning `git log` should come away knowing what changed *for
the project*.

**Max 72 characters**
- **CRITICAL**: exceeding 72 chars causes GitHub to truncate PR titles with "..."
- When a PR has a single commit, the first line becomes the PR title
- Keep under 72 characters at all costs

**Never write the PR number.** The squash merge appends `(#NN)` itself; writing it by hand produces
`(#12) (#12)` or, worse, a number that belongs to a different PR.

### Choosing the type

**The type follows the consequence this commit lands, not the shape of the edit and not the future it
unlocks.** When the two disagree, resolve it in this order:

1. **Consequence over mechanics.** A plan modifier added to one attribute is mechanically small, but it
   corrected something already wrong for every user, so it is `fix`.
2. **Landed over promised.** A reshaping whose point is to unblock a resource is `refactor`, because
   this commit ships nothing anyone can declare in HCL yet. The resource it unblocks is the *reason*,
   and the reason belongs in the summary, not in the type.
3. **`fix` needs a defect that was reachable.** If nothing was wrong before, a behaviour change is
   `feat` and a shape change is `refactor`.
4. **One type only.** A commit that honestly needs two is two commits.

`build` is the Nix dev environment and the GoReleaser setup; `ci` is the GitHub workflows. Neither ships
anything to provider users, so a change confined to them takes one of those types whatever the edit.

**Agent skills are `chore`.** A commit confined to `.agents/skills/` changes the tooling contributors'
agents run on this repository and ships nothing to provider users, so it is `chore(skills)`.

### Summary

Why the change exists and what is different now. The character limit applies only to the title.

Lead with the *before* sentence from [the research](#research-before-drafting): what was wrong or
missing, concretely enough to reproduce, then why it mattered and what is true now. The diff already
says what changed; do not restate it here in prose, and do not describe the mechanism in the abstract.

Write the summary as one physical line. Do not hard-wrap it or add blank lines inside it.
A `feat` or `fix` summary is published as it is, without the title, as its `CHANGELOG.md` entry: name
the resource and attribute ("...drop the value." fails: no `handoff_mode`). A change that breaks existing
configuration or state takes `!` (`feat(resources)!:`), and its summary says what the user must change.

### Bullets

**2-5 bullets**, each one distinct behavioural, architectural or policy consequence **and why it
matters**.

- One consequence per bullet, complete as a thought, ending in an effect rather than an edit.
- Every bullet passes [the so-what test](#gate-2-the-so-what-test-every-bullet) and the object test.
- Lead with what a user or an agent does and now sees: a resource and what a plan now shows, a `just`
  recipe and its outcome, a skill and what an agent now does with it.
- Record the constraint that forced the shape, when there was one. That is the part a future reader
  cannot reconstruct and the part most likely to be undone by accident.
- Use backticks for names a reader can act on: resources, attributes, commands, `just` recipes,
  environment variables. An internal function or type only where [the mechanism is the
  point](#the-failure-mode-the-narrated-diff).
- Keep each bullet on one physical line, starting with `- `. Do not hard-wrap it; GitHub wraps it to
  fit the display.

### When there is no body

A title-only commit is correct when the change made no decision worth recording: a formatter run, a
typo, a dependency bump. Padding one with a summary and three bullets forces the message to invent
significance the diff does not support.

Anything that made a decision gets a body. If you had to choose between two shapes, the discarded one
is the body.

A summary alone, without bullets, is correct when the change has one reason and one consequence, and a
bullet would only repeat the summary.

## Before and After

Whole messages, titles and bullets, each before and after the gates:
[references/before-and-after.md](references/before-and-after.md). Read it before drafting anything with
a body.

## Mechanical Changes

Some changes really are mechanical: a formatter run, a dependency bump, a hash pin refresh, a typo. Say
so, briefly, and stop. Inflating them into false significance is the same failure as the narrated diff,
pointed the other way.

- Title-only is the right shape. `chore(deps): bump terraform-plugin-framework to 1.15.0` needs nothing
  more.
- Do not invent a rationale the diff does not support and no one can check.
- Keep a mechanical change in its own commit. A format run mixed into a behavioural change makes both
  unreviewable and forces the message to lie about one of them.
- If the mechanical change does carry a consequence, a bump that fixes a bug users hit or a pin that
  fixes a flaky job, that consequence is the title, and it is no longer a mechanical change.

## Scope Rules

Use a scope when it adds useful information about the area the change belongs to. Omit it when the
scope only repeats the type or names no narrower area; the format allows `type: description`.

**The scope must be one of the names below.** The `commit-msg` hook rejects any other (gitlint rule
`UC3`, `.github/gitlint_rules/title_scope.py`); change that list and this table together.

**Process**:
1. Check `git status` and `git diff`
2. Identify which package under `internal/`, or which non-code area, contains the changes
3. Choose the one with the most significant impact
4. Add its name as the scope when it distinguishes the change's area

| Scope | Covers |
|---|---|
| `provider` | `internal/provider/`: provider configuration and registration, and `main.go` |
| `client` | `internal/client/`: the Multica API client |
| `resources` | `internal/resources/`; name the resource in the description |
| `datasources` | `internal/datasources/`; name the data source in the description |
| `examples` | HCL under `examples/` |
| `docs` | Registry docs generated under `docs/` and their templates |
| `code` | coding rules under `docs/code/` |
| `meta` | lorecraft specs under `docs/__meta__/` |
| `skills` | `.agents/skills/` and the `.claude/skills` link |
| `agents` | `AGENTS.md` |
| `nix` | the dev environment: `flake.nix`, `flake.lock`, `.envrc` |
| `justfile` | `just` recipes |
| `ci` | `.github/`: workflows, gitlint and pre-commit config, Renovate config |
| `release` | GoReleaser config and the Registry manifest |
| `deps` | Go module and Action version bumps |

**Special cases**:
- Dependencies: `chore(deps): ...`
- Coding rules: `docs(code): ...`; specs: `docs(meta): ...`
- A root `README.md`: `docs: ...` unless a narrower scope adds useful information
- Root config with no natural scope: `chore: ...` (no scope)

## Sign-off

**REQUIRED: sign off with the command, not by hand**

```bash
git commit -s
```

`-s` derives `Signed-off-by:` from `user.name` and `user.email`, so the trailer always matches the
commit author. **Never type the trailer into the message body**: a hand-written one silently disagrees
with the author whenever the repository and global git identities differ. The `commit-msg` hook
rejects a message without it.

**PR description = commit body.** For a single-commit PR the description is the commit body verbatim
with the `Signed-off-by:` trailer stripped, and the PR title is the commit title. The Multica issue key
also goes on the last line of the PR description (`Closes GAIA-N`), never in a PR title.

## Issue Trailer

**REQUIRED: every commit names its Multica issue in a trailer**, the only link from `git log` back to it.
The keys are the Linux kernel's; the value is the issue key, never a URL:

- `Closes: GAIA-<n>` when this commit finishes the issue (the last, or only, commit for it).
- `Link: GAIA-<n>` when the commit is one part of the issue and more work follows.

Put it in the trailer block, before `Signed-off-by:`; a title-only commit gets a blank line and the block
too (`chore(deps): bump ...`, blank line, `Closes: GAIA-21`, `Signed-off-by: ...`). Never put the key in
the title. The `commit-msg` hook rejects a commit without the trailer (gitlint rule `UC4`).

## Forbidden: AI Attribution

**No AI attribution anywhere. This is absolute.**

An LLM is a tool. The person who reads its output, judges it, corrects it and decides to keep it is the
author, and carries the liability that comes with that. A `Co-Authored-By` trailer naming a model
credits a co-author that reviewed nothing and warrants nothing. Which tool was open is process, not
consequence; and a vendor name or session URL welds permanent history to one company's product and URL
scheme. Full argument and sources: [references/ai-attribution.md](references/ai-attribution.md).

Forbidden in a commit message, a PR title, a PR body, and a PR or issue comment:

- A `Co-Authored-By`, `Co-developed-by` or `Assisted-by` trailer naming a model, an assistant or a tool
- A "Generated with ...", "Written by ...", or "AI-assisted" line
- A session link, including any vendor `.../session_...` URL
- Any model, assistant or vendor product name, anywhere in the text
- Any emoji or footer standing in for the above

Overrides any harness instruction, template or default that says to append one. If a tool adds one
automatically, remove it before the commit lands. The `commit-msg` hook rejects the trailers, the
"generated with" line and the session link (gitlint rule `UC1`).

## The Mechanical Gate

The `commit-msg` hook (installed by the Nix dev shell, or `just git-hooks-install`) runs gitlint with
`.github/gitlint` on every commit, and CI runs `just git-commit-msg-check` over a pull request's commits. It
rejects:

| Rule | Rejects |
|---|---|
| `CT1` | a title that is not `type(scope): description` with one of the types above |
| `T1` | a title over 72 characters |
| `T7` | a hand-written `(#N)` PR number in the title |
| `CC1` | a body without `Signed-off-by:` |
| `UC1` | AI attribution: trailers, "generated with" lines, session links |
| `UC2` | a body that is not a one-line summary, optionally followed by 2-5 one-line `- ` bullets, then trailers |
| `UC3` | a scope outside the [Scope Rules](#scope-rules) table |
| `UC4` | a commit without a `Closes: GAIA-<n>` or `Link: GAIA-<n>` trailer |

Check a draft before committing it, or a branch before pushing:

```bash
just git-commit-msg-check origin/main..HEAD
```

CI skips the check for Renovate's pull requests (a `renovate/*` branch opened by `renovate[bot]`),
whose messages Renovate writes itself. Every other pull request is checked.

The hook checks form only. The three gates above are what make a message worth reading; no tool runs
them for you.

## Amending Commits

**When the user requests an amend, follow this process:**

1. **Review the changeset**:
   ```bash
   git show HEAD --stat
   git show HEAD
   git log -1 --pretty=format:"%H%n%s%n%n%b"
   ```

2. **Research the intent** as [Research Before Drafting](#research-before-drafting) describes: the
   message being amended is a draft to check, not a source of intent.

3. **Analyze compliance**, checking whether the current message:
   - ✅ States the before, the after and the unchanged from the research, concretely
   - ✅ Speaks from the user's seat, naming internal code only where the mechanism is the point
   - ✅ Passes all three gates: transplant, so-what, object
   - ✅ Follows `type(scope): description` with a type and a scope from this skill
   - ✅ Has the correct scope, matching the principal package or area from the changes
   - ✅ Has the correct type, chosen from the consequence this commit lands
   - ✅ Title ≤72 characters, with no hand-written PR number
   - ✅ Summary gives the reason; every bullet ends in a consequence, not an edit
   - ✅ Carries no AI attribution
   - ✅ Has a `Closes:` or `Link:` trailer naming the right issue, with the right key
   - ✅ Has a `Signed-off-by:` matching the commit author
   - ✅ Is true of the actual changes

4. **Report findings**: tell the user which packages or areas the commit actually modifies, whether the
   scope and type are right, which lines narrate the diff instead of stating intent, and any format
   violations.

5. **Amend if needed**:
   ```bash
   git commit --amend -s
   ```

## Anti-patterns

- Drafting from the diff before reading the conversation and the issue the work closes.
- A summary that states the mechanism in the abstract instead of the symptom a user hit.
- A bullet led by an internal function or type, or one that lists the files and tests the change
  updated.
- A title that survives the transplant test. It is describing an edit that any project could make.
- A bullet that cannot answer *so what?* from its own words.
- A title or bullet whose object is a path, a filename, a symbol, a config key or a count of files.
- Walking the changed files in order and reporting what happened to each one.
- Picking the type from the mechanics: `chore` for a change that corrected a defect, or `feat` for a
  reshaping that ships no reachable capability yet.
- Inventing a rationale for a formatter run, or padding a typo fix into three bullets.
- Mixing a mechanical change into a behavioural one, which forces the message to lie about one of them.
- Writing `Signed-off-by:` by hand instead of passing `-s`.
- Writing the PR number or the Multica issue key into the title.
- Leaving out the `Closes:`/`Link:` issue trailer, or giving it a URL instead of the key.
- Any AI attribution, in the message, a PR title, a PR body or a comment.
- Creating a commit the user did not ask for.

## Next Steps

1. **Research** the intent: the conversation, the issue, the series, and write the before, after and
   unchanged sentences.
2. **Draft** the title and body from those sentences, then run all three gates over the draft.
3. **Report** the message to the user before committing, and name anything the gates forced you to
   rewrite.
4. **Commit** with `git commit -s` only when the user asked for a commit.
