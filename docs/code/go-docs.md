---
name: "go-docs"
description: "Comments: doc comments on every exported identifier and package starting with its name, // comments for editors explaining why not what, Description on every schema attribute. Load when writing a doc comment, a // comment, or a schema Description"
type: "core"
scope: "global"
---

# Doc Comments and Comments

## 1. Two Audiences, Two Channels

A **doc comment**, directly above a declaration, is for a caller: what the identifier does and what it
promises. A `//` comment inside a body is for an editor: why the code is the way it is. Never write a
comment that restates the code.

## 2. Every Exported Identifier and Package Is Documented

Every package has one `// Package <name> ...` comment, in `doc.go` when it is long and in `<name>.go`
otherwise. Every exported type, function, method, constant and variable has a doc comment that is a full
sentence starting with the identifier's name.

A method that implements a framework interface on an unexported type (`Metadata`, `Schema`, `Create`, ...)
needs no doc comment: the interface documents it, and the type's own comment says what it manages.

```go
// ❌ Bad — restates the signature and starts with the wrong word
// This function gets an agent.
func (c *Client) GetAgent(ctx context.Context, id string) (*Agent, error)
```

```go
// ✅ Good — says what a caller needs and the error it can match
// GetAgent returns the agent with the given ID, or an error wrapping
// ErrNotFound when the workspace has no such agent.
func (c *Client) GetAgent(ctx context.Context, id string) (*Agent, error)
```

## 3. Schema Descriptions Are User Documentation

Every schema attribute, resource and data source sets `Description`. tfplugindocs renders it into the
Registry docs, so it is written for a Terraform user: what the value means, its default, and its environment
fallback if any.

## 4. TODOs Name What Is Missing

A deferred change is `// TODO: <what is missing and why>`, one line, never a bare `// TODO`.

## Checklist

- [ ] Every package has a `// Package <name>` comment, in `doc.go` or `<name>.go`
- [ ] Every exported identifier has a doc comment starting with its name, except framework methods on unexported types
- [ ] `//` comments explain why, never restate what
- [ ] Every schema element sets `Description`, written for Terraform users
- [ ] Every TODO says what is missing

## References

- [go-naming](go-naming.md) - Related: Owns the names the doc comments start with
- [principle-readability](principle-readability.md) - Foundation: Comments where code must be subtle
