---
name: "code"
description: "Code corpus spec. Load when creating or editing code rules in docs/code/"
type: "meta"
scope: "global"
---

# Code Documentation Format

**MANDATORY for ALL code rules in `docs/code/`**

## Table of Contents

1. [Core Principles](#1-core-principles)
2. [Frontmatter Requirements](#2-frontmatter-requirements)
3. [Naming Schema](#3-naming-schema)
4. [Cross-Reference Rules](#4-cross-reference-rules)
5. [Document Structure](#5-document-structure)
6. [Content Guidelines](#6-content-guidelines)
7. [Template](#7-template)
8. [Checklist](#8-checklist)

---

## 1. Core Principles

The corpus in `docs/code/` is **the code rules**, also called the code rules or the code guidelines; the names mean the same thing, and a single member of it is a **code rule**.

### Code Rules Are Authoritative

**CRITICAL**: The code rules are the **ground truth** for how code should be written.

- If a code rule exists, the implementation **MUST** follow it
- If code diverges from a documented rule, the code is wrong OR the rule must be updated
- Engineers **MUST** keep code rules accurate - outdated rules are unacceptable
- When rules evolve, update the code rule in the same change

### Code Rules Describe This Codebase

Code rules describe conventions that **exist in this repository's Go code** (`internal/`, `main.go`), not conventions imported from other ecosystems or aspirational ones.

- Before writing a rule, find the code that already demonstrates it — then write the example from scratch, without citing that code ([§6](#6-content-guidelines))
- Do not document tooling the repository does not use
- If a code rule proposes a new convention, apply it to the code in the same change

The demonstrator is a check the **author** performs, not a citation the **doc** carries. A convention nothing demonstrates is not a convention this repository has; a doc that proves it by quoting a module has merely made a copy that will drift.

### One Document, One Responsibility

**A code rule has exactly one reason to change.** The Single Responsibility Principle applies to these documents as it does to the modules they govern.

Decide a rule's home by asking what would force it to be rewritten:

| The rule changes when…          | It belongs in…                   |
|---------------------------------|----------------------------------|
| Declaration syntax changes      | The group's declaration document |
| A call-time API changes         | The group's usage document       |
| A naming convention changes     | `go-naming`, or `go-fn-names` for a function |
| The build or manifest changes   | The `go-*` document that owns `go.mod` |
| A third-party signature changes | The document that owns that seam |

**Each rule has exactly one home.** Siblings **link**; they do not restate. A rule stated in two docs has two places to rot and no authority when they disagree — the reader cannot tell which one is stale. Cross-reference with a one-line pointer instead of repeating the rule or its example.

A group's parent doc (`go-packages`, `tf-resources`) is itself a **code rule with content**, not an index. Do not add a doc whose only job is to route to its siblings: frontmatter discovery already does that, and a hand-maintained routing table is a second source of truth that goes stale silently.

### A Group's Prefix Names Its Subject

A code rule filed under a prefix must be **about that subject**. `tf-*` is about how this provider models Terraform resources and attributes; a code rule that merely _calls_ the API from a resource does not belong there. Ask what the code rule is about, not what it touches — a doc about the API client's HTTP errors is about the client, however much a resource handles them.

### Rules Are Conventions, Not Module Facts

`docs/code/` carries conventions that **generalize across the project**. A rule that applies to exactly one module or one third-party seam is not a convention: it is a fact about that code, and it belongs **in that code** — a package doc comment, or a comment at the declaration.

The test is where a reader needs it. Someone editing one resource is looking at that resource's file, not searching `docs/code/` — so a quirk of one Multica endpoint, and the comment that must accompany it, are documented at the declaration. A rule that restates a single module's contract is a copy that drifts from the code it describes.

Promote a module fact to a rule only when it recurs across packages and a reader must apply it to code they have not seen yet.

### Code Rules State Rules, Not Records

**A code rule states the rule in the imperative present.** It is not a record of how the codebase got here.

Write "untrusted input is validated at the boundary", not "we are adopting X" or "this replaces the hand-written guards we used to carry". Migration narrative, the case for a past decision, and rebuttals of the alternatives are **commit messages and PR descriptions**, not rules. A reader arriving in a year needs to know what to type, not what was argued.

Rules must be **independent of project status** — anything true only of today's snapshot rots silently, because nobody re-checks a doc. Keep these **out** of `docs/code/`:

| Do not document                                     | Because                                          | Put it in                     |
|-----------------------------------------------------|--------------------------------------------------|-------------------------------|
| Dependency versions, pins, beta/release status      | Changes on every upgrade                         | Commit message or PR description |
| Benchmark figures and measured timings              | Measured once, on one machine, never re-measured | Commit message or PR description |
| Whether a tool is installed, or its install command | Setup state, not a coding rule                   | Commit message or PR description |
| An inventory of every site a rule applies to        | Must be edited whenever a site is added          | One fabricated example        |

**Enumerating every instance** of a convention is an inventory, and an inventory is a maintenance burden that a code rule does not need: show one fabricated example and state the test the reader applies to their own case.

Linking to an external source (a paper, a spec, a canonical blog post) is fine — see the `External References` section in the `principle-*` docs. Linking to a dependency's release notes, migration map, or install instructions is status.

### A Document's Path Selects Its Specs

Nothing registers a code rule with a spec: the document's own path resolves it.

- A document at `docs/<corpus>/<name>.md` is governed by `docs/__meta__/<corpus>.md`, the **corpus
  spec**, which applies to every document directly in that directory; the checks ignore a
  subdirectory, and §3 forbids one.
- It is **additionally** governed by every `docs/__meta__/<corpus>-<namespace>.md` whose namespace equals the
  document's name or is a hyphen-delimited prefix of it; a `<corpus>-<a>-<b>.md` would govern `<a>-<b>.md` and
  `<a>-<b>-*.md`. So a `principle-*` document answers to `code.md` and to the extension its prefix selects,
  which `ls docs/__meta__/code-*` shows. This spec names none of its extensions: a base does not know
  what extends it.
- **The layers stack, broad to narrow.** The corpus spec is a whole rule set applied on its own; the
  namespace spec states only what it adds or narrows, and it cannot release a document from what the
  corpus spec already said. That is what a namespace spec is for: a rule that holds for a
  group but not for the corpus goes there, and stays out of the corpus file rather than becoming a condition
  inside it.
- **A namespace is a group only once a spec names it.** Documents no `code-<namespace>.md` matches
  are governed by `code.md` alone. That is the normal case, not a
  gap to fill. Add a namespace spec when a group's members genuinely share rules the rest of the
  corpus does not.
- **Matching is by name and nothing else.** A spec starts governing the moment its name resolves, and
  a group renamed under `docs/code/` stops matching the spec it used to — rename both in the same
  change.

Read the relationship in either direction from the shell:

```bash
ls docs/code/<namespace>.md docs/code/<namespace>-*.md   # from a spec, the documents it governs
ls docs/__meta__/code*                                    # from a document, the specs that govern it
```

### Discoverability Through Frontmatter

Code rules use YAML frontmatter for lazy loading - AI agents query frontmatter to determine which code rules to load based on the current task context.

### Consistency and Machine Readability

This corpus spec ensures:

- **Uniform structure** across all code rules
- **Machine-readable metadata** for automated discovery
- **Clear categorization** via code rule types and scopes for organized access
- **Scalability** - easy to add new code rules following established format

### Avoid Context Bloat

Keep code rules focused and concise. Agent entrypoint docs should NOT hardcode lists of code rules - use dynamic discovery instead.

[code.spec.json](code.spec.json) makes "focused and concise" decidable with two measures:

- **Word caps keep each section concise**, enforced by `lorecraft check` as `LC403`. One caps an optional `Rule` section, one every other section of the
  document's own, and one the `Checklist`. A word is a whitespace-delimited token of prose; fenced code and table
  rows are not counted, so an example costs no words. A section's cap covers its H3 subsections. A section over
  its cap is split or moved, not compressed.
- **A token budget keeps the document cheap to load**, enforced by `lorecraft check` as `LC401`. It covers the whole file, frontmatter, code and tables
  included, since an agent pays for every character it reads, and counts OpenAI's `o200k_base` tokens, the same
  whichever agent reads the document. A document over it is split, or its examples trimmed.

---

## 2. Frontmatter Requirements

This section is the operative rule, and the `frontmatter` key of [code.spec.json](code.spec.json)
beside it is the same rule in a form a checker applies — `lorecraft check` validates every document's
frontmatter against it with the frontmatter rules (`LC2xx`), and `just check-docs` runs that over this corpus. A document is additionally
narrowed by every `code-<namespace>.md` spec whose namespace matches its name
([§1](#1-core-principles)); the narrowing adds to what this section requires and never relaxes it.

**CRITICAL**: Every code rule MUST begin with valid YAML frontmatter:

```yaml
---
name: "spec-name-kebab-case"
description: "Brief description. Load when [trigger conditions]"
type: "principle|core|pkg|meta"
scope: "global|pkg:<name>|<purl>"
---
```

### Field Requirements

| Field         | Required | Format                       | Description                                                            |
|---------------|----------|------------------------------|------------------------------------------------------------------------|
| `name`        | YES      | `^[a-z0-9]+(-[a-z0-9]+)*$`   | Unique identifier matching filename (minus .md)                        |
| `description` | YES      | Single line, succinct        | Discovery-optimized description (see Description Guidelines below)     |
| `type`        | YES      | `principle`, `core`, `pkg`, or `meta` | Code rule category (see Type Definitions below)              |
| `scope`       | YES      | `global`, `pkg:<name>`, or a purl | Application scope: global, one package of the project, or one dependency |

**All four values are double-quoted**, as the block above writes them. YAML accepts a bare `type: core`, so
the two forms coexist happily and drift apart silently; one form means a diff on the field is always a change
of value, never a change of style.

### Type Definitions

| Type   | Purpose                          | Scope           | Characteristics                                      |
|--------|----------------------------------|-----------------|------------------------------------------------------|
| `principle` | Universal software principles | Always `global` | Best practices for optimal code quality              |
| `core` | Fundamental coding patterns      | `global`, or a dependency's purl | Applicable across entire codebase |
| `pkg`  | Package-specific patterns        | `pkg:<name>`    | Patterns for individual packages or modules          |
| `meta` | Documentation about documentation| Always `global` | Specs and conventions                           |

#### `principle` - Principle Code Rules

Universal software principles and best practices for optimal code quality. These are language-agnostic design principles that guide all implementation decisions.

The `principle-*` prefix is reserved for them, and they follow the template of the extension that prefix
selects. A rule that
only holds for one language, one layer, or one dependency is not a principle.

#### `core` - Core Code Rules

Fundamental coding standards applicable across the entire codebase: how exceptions are raised and reported, how
modules and imports are laid out, how code is documented, how tests are organized, how logging is written.
Most code rules are `core`.

A `core` code rule about using one third-party dependency is scoped to that dependency's package URL, a
[purl](https://github.com/package-url/purl-spec), written whole as its specification defines it: its
ecosystem decides the rest, as in `pkg:golang/github.com/hashicorp/terraform-plugin-framework`. A purl
always holds a `/`, which tells it from a `pkg:<name>` scope naming a package of this project. The scope
says which dependency the code rule is about, so the code rule is found from the dependency, and a change that drops
the dependency knows which code rules go with it.

#### `pkg` - Package-Specific Code Rules

Code rules scoped to individual packages, named with a group prefix followed by the package's full import path:
`pkg-` for the patterns code in the package follows, or the prefix of a group whose every member is scoped to
one package. Two layers can hold a subpackage of the same name, so the path always starts at the import package: a doc
governing `internal/client/` is scoped `pkg:internal.client`. A security companion takes the same name plus `-security`.

`scope` carries the package directory relative to the module root, dotted for nesting:
`pkg:internal.provider` for `internal/provider/`. The **filename** cannot carry an underscore or a dot,
so it converts both to `-`: a doc scoped `pkg:internal.client` is named `pkg-internal-client.md`.

A document governing a family of sibling subpackages names the family, not one member.

Reach for this type only when a rule genuinely cannot generalize; a fact about a single module belongs in that
module, not in `docs/code/` ([§1](#1-core-principles)).

#### `meta` - Specs

Specs — this document and the per-kind templates that extend it. Specs
live in `docs/__meta__/`, not `docs/code/`, and are the only type that may reference each other.

### Type and Scope Are Paired

The two fields are not independent. A document that breaks one of these pairings is malformed:

| Constraint | Meaning |
|------------|---------|
| `type: principle` | ⇒ `scope: "global"` |
| `type: core` | ⇒ `scope: "global"`, or the purl of the one dependency the code rule is about |
| `type: pkg` | ⇒ `scope: "pkg:<name>"` |
| `name: pkg-<x>` | ⇒ `type: pkg` (a `pkg-` name implies the type; a group of package-scoped documents may carry it under its own prefix) |
| `type: meta` | ⇒ `scope: "global"`, and the file lives in `docs/__meta__/` |

### Description Guidelines

Write descriptions optimized for dynamic discovery. Unlike skills (which are executed), code rules are loaded to guide implementation. Your description must answer two questions:

1. **What does this document explain?** - List specific rules or concepts covered
2. **When should an agent load it?** - Include trigger terms via a "Load when" clause

**Requirements:**
- Written in third person (no "I" or "you")
- Include a "Load when" clause with trigger conditions
- Be specific - avoid vague words like "overview", "various", "handles"
- No ending period

**Examples:**
- ✅ `"ImportState and 404 drift handling. Load when adding or changing a resource"`
- ✅ `"Error wrapping with %w and diagnostics. Load when returning or reporting an error"`
- ✅ `"Sensitive attributes and log redaction. Load when adding a secret attribute"`
- ❌ `"Module organization patterns"` (missing "Load when" trigger)
- ❌ `"This document describes error handling"` (too verbose, missing trigger)
- ❌ `"Rules for testing"` (too vague, missing trigger)

### Discovery Command

The discovery command extracts the frontmatter fields of every code rule for lazy loading:

```bash
grep -m 3 -E '^(description|type|scope):' docs/code/*.md
```

---

## 3. Naming Schema

**Principle:** prefix = group. Files sharing the same first kebab-case segment form a discoverable group.

**Format:** `<prefix>-<facet>.md`, where the facet is what the name adds to its prefix
(the segment that narrows the prefix)

### Group Shape

**This document does not list the code rules.** The corpus is discovered by reading frontmatter (see
[§2](#2-frontmatter-requirements)); an inventory here would be a second source of truth that goes stale on the
first rename, and nothing would fail when it did.

What the schema fixes is the **shape**. A group is a prefix, a member adds one segment of specificity, and a
member that specializes another adds a further segment:

```
<prefix>-*                          # the group: everything sharing a first segment
├── <prefix>-<facet>                # a member of the group
│   └── <prefix>-<facet>-<segment>  # a member that specializes its parent
└── <prefix>-<facet>
```

The groups in use are `principle-*` (universal principles), `tf-*` (how the provider models Terraform
resources, data sources and attributes), `go-*` (language conventions), and `tests-*` (how tests are
written). A
code rule that fits none of them is standalone, and a new group is created by writing its first member.

### A Prefix Names The Subject, Not The Language

A doc's prefix names **what the doc is about**. That is why `tf-*` documents carry no `go-` prefix
and are not defects: a doc about how a resource handles drift is about Terraform resources. Prefixing it
`go-resource-drift` would file it under a subject it is not about, and would claim the `go-*` group owns
everything written in Go — which is everything.

The `go-*` group is reserved for code rules whose subject genuinely **is** the language and its tooling: how
errors are wrapped, how packages and imports are laid out, how `go.mod` is written.

Specialization nests by name, not by directory: a `tf-attrs-sensitive` refines `tf-attrs`, and a
`go-errors-wrap` would refine `go-errors`. The parent is a code rule with its own
content, never a router to its children.

### Naming Rules

1. **Use kebab-case** - All lowercase, words separated by hyphens
2. **Prefix = group** - Shared first segment = same group
3. **Progressively specific** - Add specificity per segment
4. **Match filename** - `name` in frontmatter MUST match filename (minus `.md`)
5. **Flat directory** - All files at `docs/code/` root (no subdirectories)
6. **Package code rules** - Use a group prefix, `pkg-` by default, followed by the package's full import path, with
   underscores and dots converted to hyphens

### Benefits

- **Discoverable** - Searching a prefix finds all related code rules
- **Grouped** - Related documents sort together alphabetically
- **Scalable** - Easy to add new documents within a group
- **Organized** - Natural grouping when listing files

---

## 4. Cross-Reference Rules

Code rules may reference other code rules to establish relationships. Cross-references use defined relationship types and follow directional rules based on document type.

### Relationship Types

| Type | Meaning | Example |
|---|---|---|
| `Related` | Sibling in same prefix group | tf-resources <-> tf-attrs |
| `Foundation` | Principle or core code rule, a code rule builds on | pkg-internal-client -> principle-readability |
| `Companion` | Paired doc for same package | pkg-internal-client-security -> pkg-internal-client |
| `Extends` | Specializes/refines another code rule | tf-attrs-sensitive -> tf-attrs |

### Direction Rules

| From Type | Can Link To |
|---|---|
| `principle` | Other principle patterns (`Related`) |
| `core` | Principle patterns (`Foundation`), other core patterns (`Related`, `Extends`) |
| `pkg` | Principle/core patterns (`Foundation`), own companion (`Companion`), a pkg doc it specializes (`Extends`) |
| `meta` | Other specs only (`Extends`) |

**Key principles:**
- Principle code rules are standalone and link laterally to other principle code rules
- Core code rules link laterally to related or parent core code rules, and may reference principle code rules as foundation
- Package code rules reference the principle/core code rules they depend on, plus a companion or the package doc they specialize
- Specs only reference the corpus spec they extend
- An extension names its base and a base names none of its extensions

### References Section Format

```markdown
## References
- [tf-attrs](tf-attrs.md) - Extends: Attribute modelling
- [principle-readability](principle-readability.md) - Foundation: Code a newcomer can follow
- [pkg-internal-client](pkg-internal-client.md) - Companion: The package this security checklist covers
```

### Examples

- ✅ `tf-attrs-sensitive` -> `tf-attrs` (Extends: core to core)
- ✅ `pkg-internal-client` -> `principle-readability` (Foundation: pkg to principle)
- ✅ `pkg-internal-client-security` -> `pkg-internal-client` (Companion: the extension names its base)
- ✅ `tf-resources` <-> `tf-attrs` (Related: core siblings)
- ❌ `code` -> `tf-resources` (specs only reference other specs)
- ❌ `tf-resources` -> `pkg-internal-client` (core cannot reference pkg code rules)

---

## 5. Document Structure

### Required Sections

[code.spec.json](code.spec.json) beside this file holds the outline below in machine-checkable
form, together with the word caps and token budget of [§1](#1-core-principles). `lorecraft check` applies the
outline with the `LC3xx` rules, and the caps and the budget with the `LC4xx` rules. A
document that a namespace spec matches takes its section outline from the narrowest
`code-<namespace>.md` spec that matches its name instead of the general shape below; the general
shape governs every document no namespace spec matches ([§1](#1-core-principles)).

Every code rule should follow this general structure:

| Section | Required | Description |
|---------|:--------:|-------------|
| H1 Title | Yes | Human-readable document title |
| Scope line | Optional | Bold line naming what the document governs; written only where `scope` cannot say it |
| Main content sections | Yes | Rule content organized by topic |
| Checklist | Yes | Verification checklist for rule compliance |
| References | No | Cross-references to related code rules (follow type rules) |
| External References | No | Links to external articles, books, or specs |

**The order above is the order on the page.** The Checklist is the last thing a reader *does* in the
document; References and External References are navigation away from it, and they are a pair that stays
adjacent. A document that puts References before the Checklist splits that pair the moment it gains an
External References section.

### The Scope Line Is Written Only When It Narrows

A bold line under the H1 is warranted **only when it says something the `scope` field cannot**. Every code
rule is mandatory — [§1](#1-core-principles) establishes that for the whole corpus — so a line announcing
that a `scope: "global"` document applies to all code states three facts already stated by the frontmatter,
the title, and the corpus's own authority. It is ceremony, and ceremony drifts: it is not read, so nobody
notices when it stops matching.

Write the line when the document governs **less than its `scope` implies** — a kind of item, a file type, a
subset of packages, a decision point:

```markdown
✅ Governs something `scope` cannot express
**MANDATORY for ALL acceptance tests in the project**
**MANDATORY for ALL `go.mod` files in the project**
**MANDATORY for ALL resource schemas declared in the project**

❌ Restates `scope: "global"` and the corpus-wide mandate
**MANDATORY for ALL Go code in the project**
**MANDATORY for ALL code in the project**
```

Where the line is written, the scope phrase is **"in the project"**, never a product name: a product name
carries no scope information and does not survive a rename. Where it is not written, the H1 and the `scope`
field carry the whole answer.

### Optional Sections

Include when relevant:

- **Table of Contents** - For lengthy documents
- **Complete Examples** - Comprehensive usage examples
- **Configuration** - Setup and configuration guidance

**CRITICAL**: No empty sections allowed. If you include a section header, it must have content. Omit optional sections entirely rather than leaving them empty.

---

## 6. Content Guidelines

### Code Examples Are Illustrations, Not Citations

**Every example is fabricated, and no example cites a module.** An example exists to _illustrate_ the
rule the doc states — the least code that carries the convention, invented for the purpose, standing
on its own.

This is deliberate, and it is the opposite of what a citation buys. A `// ✅ Good — internal/resources/agent.go`
attribution makes a doc feel checkable, but it is a **copy of a module living in a second file**, and
it rots exactly like any other copy: the package is renamed, the helper moves, the signature grows an
argument, the code the doc quotes is deleted — and now the code rule is wrong about the repository
in a way nobody notices, because nobody re-reads a doc when they edit the code it quotes.

A fabricated example cannot drift, because it makes no claim about the codebase. It says "here is
what the rule looks like", not "here is where the rule lives" — and only the first of those is the
doc's job.

So:

- **Never write a file path into an example**, in the `# ✅ Good —` comment or anywhere else. The
  comment says _why_ the example is good or bad, never _where_ it came from.
- **Never assert, in prose, that a named module does the thing.** "`internal/resources/agent.go`
  does X" is a citation wearing a sentence, and it rots on the next rename. State the rule.
- **Prefer invented names.** Illustrative subjects (`widgetResource`, `widgetModel`, `client.GetWidget`) are
  preferred precisely because they are obviously not an inventory of the project. A real type or function name
  may appear where no invented one serves as well. It is used as vocabulary, and the example still claims nothing
  about where the name lives or what its signature is.
- **Stay as close to the real code as the rule allows.** Fabricated does not mean generic. An example should
  look like something this project would plausibly contain — the same domain vocabulary, the same shapes,
  the same error handling, the same diagnostics style — so a reader recognizes their own code in it. `foo`/`bar`
  and toy domains (shapes, animals, a restaurant) teach nothing, because the reader has to translate before they
  can apply the rule, and the translation is where the rule gets lost. Write the example you would have
  written had you been solving the real problem, then rename everything.

Three things stay exact, because they are what the doc is teaching rather than evidence for it:

- **Third-party and stdlib APIs**: `schema.StringAttribute`, `resource.ImportStatePassthroughID`, `tflog`, `net/http`, `fmt.Errorf`.
  A doc that gets these wrong teaches the wrong thing.
- **The names of packages and subpackages.** The import package, its layers and the subpackages declared
  under them — written as they really are, never disguised. These are the project's vocabulary,
  and a reader who cannot map an example onto the package it concerns has to translate before they can
  apply the rule, which is the same cost a toy domain imposes. Invented substitutes are at their worst
  in a doc whose subject **is** naming, where the fabrication defeats the lesson. What must not follow
  the name is the package's **API** as evidence: do not import from a real module path or copy a real
  signature, because those drift and the name does not.
- **A subpackage that a rule names as its subject.** A rule that says "every checker returns findings
  rather than raising" is stating the convention, not citing a module. The test is whether the name is
  the **rule** or the **proof**. Evidence rots; a rule is what the reader came for.

A fabricated example is still written in this project's stack and style: it is `gofmt`-formatted and passes `go vet`, and it never demonstrates tooling the repository does not use.

Naming a **path pattern** is not a citation and stays allowed, because it is the convention itself:
`internal/resources/<name>.go`, `internal/<pkg>/*_test.go`, `examples/resources/<type>/`. What is banned is pointing at one real module
as evidence.

The `Good` / `Bad` pair still carries the argument. A **Bad** example is the mistake the rule exists
to prevent, and it is at its strongest when it names the cost concretely — "this planned a replace on every
apply after a server-side rename and no test noticed" teaches more than a bare `foo`. Invent
the war story if you must, but keep it specific: the point is the failure mode, not the provenance.

**A convention must still exist in the Go code to be documented** ([§1](#1-core-principles)) — that
requirement is unchanged, and it is on the _author_ to have verified it. What changed is that the doc
no longer proves it by quoting a file, because that proof expires.

### Examples Are Labelled With One of Three Markers

Every example opens with a comment naming its verdict, using one of exactly three markers:

| Marker | Means                                                                 |
|--------|------------------------------------------------------------------------|
| `# ✅ Good —` | This is the form to write                                       |
| `# ❌ Bad —`  | This is the mistake the rule exists to prevent                  |
| `# 🔶 Acceptable —` | Permitted under a stated condition, not the default       |

The emoji is the point: it is scannable in a long document, survives being pasted into a review comment, and
reads at a glance in a rendered page where a bare `# Good` disappears into the code. Three markers is the
whole vocabulary — no fourth verdict, and no `CORRECT`/`WRONG` shouting.

The em dash is followed by the reason, never a restatement of the verdict: `# ❌ Bad — this silently drops
every finding after the first one in a section` says something; `# ❌ Bad — wrong` does not. What that clause
must contain is governed above: the failure mode and what it cost, never where the code came from.

### DO

- Keep rules focused and actionable
- Label every example `// ✅ Good —`, `// ❌ Bad —`, or `// 🔶 Acceptable —` (`#` in HCL)
- Include code snippets showing correct and incorrect usage, in Go (or HCL for configuration)
- Fabricate every example: the least invented code that carries the convention
- Verify a real module demonstrates the convention before documenting it — then write the example from scratch
- Name path patterns (`internal/resources/<name>.go`, `internal/<pkg>/*_test.go`) where the convention is about layout
- Use consistent terminology throughout
- Include a verification checklist at the end
- Explain the reasoning behind rules

### DON'T

- Duplicate content from feat docs (link instead)
- Restate a rule that another document already owns (link instead)
- Restate a single module's contract (document it in that module instead)
- Cite a module in an example, or point at one in prose as evidence (it is a copy, and it drifts on the next rename)
- Transcribe real code into an example, verbatim or lightly edited
- Document a convention no package in `internal/` demonstrates (a convention nothing demonstrates is not one)
- File a code rule under a prefix whose subject it is not
- Cover more than one responsibility in a doc, or add a doc that only routes to its siblings
- Narrate a migration, or argue the case for a decision already made
- Record dependency versions, release/beta status, benchmark figures, or tool install state
- Inventory every site a rule applies to (show one fabricated example instead)
- Include project-specific business logic
- Hardcode paths that may change frequently
- Add speculative or planned rules
- Document tooling the project does not use
- Use vague descriptions ("various", "multiple", "etc.")
- Leave optional sections empty (omit them instead)

---

## 7. Template

Use this template when creating new code rules:

````markdown
---
name: "{{spec-name-kebab-case}}"
description: "{{Brief summary. Load when [trigger conditions], no period}}"
type: "{{principle|core|pkg|meta}}"
scope: "{{global, pkg:<name>, or a dependency's purl}}"
---

# {{Document Title - Human Readable}}

**MANDATORY for {{what this governs}}** {{OPTIONAL - only where `scope` cannot say it; omit otherwise}}

## Table of Contents {{OPTIONAL - for lengthy documents}}

1. [Section Name](#section-name)
2. [Another Section](#another-section)
3. [Checklist](#checklist)

## {{Main Content Sections}}

{{Rule content organized by topic.
Include code examples showing correct and incorrect usage.
Every example is fabricated; name no module.}}

### {{Subsection}}

{{Detailed guidance with examples:}}

```go
// ❌ Bad — {{what went wrong, and what it cost when it shipped}}
{{incorrect_example()}}
```

```go
// ✅ Good — {{why this is right, and what it prevents}}
{{correct_example()}}
```

The Good example is **fabricated**: it shows the least invented code that carries the convention, and
it names no module ([§6](#6-content-guidelines)). The comment says why, never where.

## Checklist

Before committing code, verify:

- [ ] {{Verification item 1}}
- [ ] {{Verification item 2}}
- [ ] {{Verification item 3}}

## References {{OPTIONAL - follow cross-reference rules}}

- [spec-name](spec-name.md) - Relationship: Brief description

## External References {{OPTIONAL}}

- [{{External reference title}}]({{url}})
````

---

## 8. Checklist

Before committing a code rule:

### Frontmatter

- [ ] Valid YAML frontmatter with opening and closing `---`
- [ ] `name` is kebab-case and matches filename (minus .md)
- [ ] `type` is one of: `principle`, `core`, `pkg`, `meta`
- [ ] `scope` is valid: `global`, `pkg:<name>` (snake_case, dotted for nesting), or a dependency's purl
- [ ] `type` and `scope` are paired as [§2](#2-frontmatter-requirements) requires
- [ ] `description` includes "Load when" trigger clause (no ending period)
- [ ] Frontmatter is valid YAML (no syntax errors)

### Structure

- [ ] H1 title (human readable) after frontmatter
- [ ] A scope line appears only if it narrows what `scope` already says; if present, it reads "in the
      project" rather than naming a product
- [ ] Main content sections with rule details
- [ ] Checklist section for verification
- [ ] No empty sections (omit optional sections rather than leaving them empty)

### Naming and Organization

- [ ] File located at `docs/code/` root (no subdirectories)
- [ ] Filename uses kebab-case
- [ ] Filename uses appropriate prefix for its group
- [ ] Related documents share the same prefix
- [ ] Package-specific documents are named `<prefix>-<package-name>.md`, `pkg-` unless their group has its own prefix
- [ ] Internal cross-references use correct paths

### Cross-References

- [ ] References use defined relationship types (`Related`, `Foundation`, `Companion`, `Extends`)
- [ ] Package code rules reference foundation core code rules
- [ ] A security companion names its package, and the package names no companion
- [ ] Specs only reference other specs

### Content

- [ ] Every convention documented is demonstrated by the Go code (the author checked; the doc does not cite it)
- [ ] Code examples are Go (or HCL) and are `gofmt`-formatted
- [ ] Every example is fabricated — no example cites a module, and no prose points at one as evidence
- [ ] Every example is labelled `// ✅ Good —`, `// ❌ Bad —`, or `// 🔶 Acceptable —`, with the reason after the dash
- [ ] No example is a transcription of real code, and a real type or function name appears only where no
      invented one serves as well
- [ ] Examples use this project's domain vocabulary and idioms, not toy domains a reader must translate
- [ ] The doc states rules and shows shapes; it does not enumerate the documents that exist
- [ ] Path patterns (`internal/resources/<name>.go`, `internal/<pkg>/*_test.go`) appear only where the convention is about layout
- [ ] No rule assumes tooling the project does not have

### Responsibility and Durability

- [ ] The doc has one responsibility — a single reason to change
- [ ] Every rule in it is about the subject its prefix names, not merely something that touches it
- [ ] Every rule generalizes across the project; a fact about one module or seam is documented in that module
- [ ] Every rule in it has exactly one home; siblings are linked, not restated
- [ ] The doc carries rule content (it is not a routing index for its group)
- [ ] Rules are stated in the imperative present, not as migration narrative or as the case for a past decision
- [ ] No dependency version, beta/release status, benchmark figure, or tool install state appears
- [ ] Conventions show one example rather than enumerating every site they apply to

### Discovery

- [ ] Description is optimized for AI agent discovery
- [ ] The document is found by the discovery command in [§2](#2-frontmatter-requirements)
- [ ] Trigger conditions are clear and specific

### Review

`lorecraft check` decides the frontmatter, section and length items; read the rest of this checklist by hand,
together with every `code-<namespace>.md` spec that matches the document's name.

## References

- [meta](meta.md) - Related: The meta spec every spec here follows
