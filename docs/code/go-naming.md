---
name: "go-naming"
description: "Naming: MixedCaps, initialisms kept in one case (ID, URL, HTTP, API), no package-name stutter, short consistent receivers. Load when naming a type, function, variable, receiver or constructor"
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

## Checklist

- [ ] No underscores in Go identifiers; initialisms keep one case
- [ ] No identifier repeats its package name
- [ ] Receivers are one or two letters and the same across a type's methods
- [ ] No identifier shadows a builtin or an imported package

## References

- [go-fn-params](go-fn-params.md) - Related: Owns the shape of a function's parameters
- [go-fn-names](go-fn-names.md) - Related: Owns what a function's name promises

## External References

- [Effective Go — Names](https://go.dev/doc/effective_go#names)
- [Google Go Style Guide — Decisions: Naming](https://google.github.io/styleguide/go/decisions#naming)
