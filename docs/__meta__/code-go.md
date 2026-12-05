---
name: "code-go"
description: "Structure template for `docs/code/go-*.md` code rules. Load when creating or editing a Go language convention doc in docs/code/"
type: "meta"
scope: "global"
---

# Go Code Rule Template

**MANDATORY structure for ALL `docs/code/go-*.md` documents**

## Structure

A `go-*` code rule says how Go source is written in this repository: errors, packages, imports, functions,
naming, comments. It follows [code.md](code.md) and adds three constraints.

### Frontmatter

| Field | Value | Notes |
|-------|-------|-------|
| `type` | `"core"` | A `go-*` rule says how Go is written, which is always core |
| `scope` | `"global"`, or a Go module's purl | The purl, as in `pkg:golang/golang.org/x/sync`, only when the rule is about that one dependency |

### Body

Rule sections are named by their rules, as in [code.md §5](code.md#5-document-structure). Examples are Go,
`gofmt`-formatted, and pass `go vet`.

#### References (required)

Every `go-*` rule names its neighbours: the `go-*` document it refines as `Extends`, first; siblings as
`Related`; a principle as `Foundation`.

## References

- [code](code.md) - Extends: Base code corpus spec
