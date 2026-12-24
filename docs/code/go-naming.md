---
name: "go-naming"
description: "Naming: MixedCaps, initialisms kept in one case (ID, URL, HTTP, API), no package-name stutter, short consistent receivers, client wire types as Create<X>Request, Update<X>Request and <x>JSON. Load when naming a type, function, variable, receiver, constructor or request body"
type: "core"
scope: "global"
---

# Naming

## 1. MixedCaps and Whole Initialisms

Names use `MixedCaps` or `mixedCaps`, never underscores. Initialisms keep one case: `ID`, `URL`, `HTTP`,
`API`, `MCP`, so `ServerURL` and `agentID`, never `ServerUrl` or `agentId`.

## 2. No Stutter

A name is read with its package. Do not repeat the package in the name: `client.Agent`, not
`client.ClientAgent`; `client.New`, not `client.NewClient`, when the package has one main type.

## 3. Receivers Are Short and Consistent

A receiver is one or two letters derived from the type, the same on every method: `r` for a resource, `d`
for a data source, `p` for the provider, `c` for the client. Never `self` or `this`.

## 4. Function Names Follow go-fn-names

What a function's name promises (predicates, accessors, request methods, constructors) is in
[go-fn-names](go-fn-names.md).

```go
// ❌ Bad — stutters, breaks the initialism, and uses a different receiver per method
func (self *Client) GetBaseUrl() string
```

```go
// ✅ Good
func (c *Client) BaseURL() string
```

## 5. Never Shadow a Builtin or an Import

Do not name a variable or parameter after a predeclared identifier (`len`, `new`, `error`, `string`,
`copy`) or an imported package (`url`, `path`, `client`): the shadowed name stops working in that scope.

## 6. Wire Types Say Which Way They Go

In `internal/client`, a type copied from the server's JSON is named by its role:

- What the server returns is the bare object: `Widget`. It keeps that name when a request sends it back
  unchanged as its body.
- An exported body is `Create<X>Request`, `Update<X>Request` or the method's own verb
  (`MoveWidgetRequest`). A body that create and update share is `<X>Request`.
- An unexported type that only gives a body its JSON shape ends in `JSON`: `setWidgetTagsJSON`.
- An envelope that one method unwraps is an anonymous struct in that method, without a name.

```go
// ❌ Bad — nothing says that both are request bodies, or which call sends them
type WidgetUpdate struct{}
type widgetTags struct{}
```

```go
// ✅ Good
type UpdateWidgetRequest struct{}
type setWidgetTagsJSON struct{}
```

## Checklist

- [ ] No underscores in Go identifiers; initialisms keep one case
- [ ] No identifier repeats its package name
- [ ] Receivers are one or two letters and the same across a type's methods
- [ ] No identifier shadows a builtin or an imported package
- [ ] A client request body, unless it is a response type sent back, is `Create<X>Request`, `Update<X>Request`, `<Verb><X>Request` or `<X>Request`; an unexported wire type ends in `JSON`

## References

- [go-fn-params](go-fn-params.md) - Related: Owns the shape of a function's parameters
- [go-fn-names](go-fn-names.md) - Related: Owns what a function's name promises

## External References

- [Effective Go — Names](https://go.dev/doc/effective_go#names)
- [Google Go Style Guide — Decisions: Naming](https://google.github.io/styleguide/go/decisions#naming)
