# Contributing to terraform-provider-multica

Thank you for considering a contribution. This guide covers what a pull request needs before it can be
reviewed. How the code is built, tested and checked is in [`AGENTS.md`](AGENTS.md), which this repository
writes for people and agents alike.

## AI Coding Assistants

AI coding assistants are tools, and you may use them.

**The person who submits a change is responsible for it**, whatever produced it. That person:

- reviews every line, and can explain why the change is shaped the way it is;
- makes sure the change can be contributed under this project's licences;
- signs it off, certifying the [Developer Certificate of Origin](https://developercertificate.org/);
- answers the review themselves.

**Pull requests opened by autonomous agents are closed without review**, however correct the change. That
covers an agent opening pull requests on its own, and an account run by one: no person stands behind the
change, so there is nobody to take the responsibility above.

**Commits and pull requests do not credit tools.** gitlint rejects AI attribution such as `Co-Authored-By:`
or `Assisted-by:` naming an assistant. Your sign-off is what states that you reviewed the change and stand
behind it.

## Before You Start

- **Open a GitHub issue first**, or comment on an existing one to say you are working on it, so two people do
  not solve the same thing. A change nobody asked for may be declined however good it is.
- **Work is tracked in Multica.** A maintainer copies your issue there and replies with its key
  (`GAIA-<n>`), which your commit message needs (see [Commits](#commits)).

## Making the Change

Follow [`AGENTS.md`](AGENTS.md): it names the coding rules in `docs/code/`, and its "Checks" section lists the
commands a change must pass before you push. A pull request that fails CI is not reviewed until it passes.

## One Commit per Pull Request

A pull request holds exactly one commit, and it lands on `main` as that commit. Pull requests are squash
merged, so the message you write is the one the history keeps.

- **Squash before you ask for review.** A pull request with more than one commit is not reviewed.
- **Fold review fixes into the commit.** Amend it and push with `git push --force-with-lease`, rather than
  adding a fixup commit.
- **Keep one concern per pull request.** A change that needs two commits is two pull requests: a refactor and
  the feature it unblocks are opened separately, the feature once the refactor has merged.
- **Mirror the commit in the pull request.** Its title is the commit title, never with a `(#N)` number, and its
  description ends with the issue key, `Closes GAIA-<n>`.

## Commits

The message format is in the "Git" section of [`AGENTS.md`](AGENTS.md) and the `commit` skill it points to;
`just git-commit-msg-check` checks your commits against it, as CI does. Two parts matter most to a contributor:

- **The issue trailer**, `Closes: GAIA-<n>` or `Link: GAIA-<n>`, with the key a maintainer gave you.
- **Signed off**, with `git commit -s`. The `Signed-off-by:` trailer certifies the Developer Certificate of
  Origin: that you wrote the change, or have the right to submit it, under this project's licences.

## License

Unless you explicitly state otherwise, any contribution intentionally submitted for inclusion in this project,
as defined in the Apache-2.0 license, shall be dual-licensed under the
[Apache License, Version 2.0](LICENSE-APACHE) and the [MIT License](LICENSE-MIT), without any additional terms
or conditions.
