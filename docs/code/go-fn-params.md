---
name: "go-fn-params"
description: "Function parameters: context.Context first and named ctx, never stored in a struct, a parameter struct past four parameters, no bool flag parameters. Load when declaring a function, adding a ctx parameter, or a signature grows"
type: "core"
scope: "global"
---

# Function Parameters

## 1. Context Comes First

A function that does I/O, or calls one that does, takes `ctx context.Context` as its first parameter,
after only the receiver. Pass the `ctx` the framework handed the CRUD method all the way down; never
create `context.Background()` below `main`, and never store a context in a struct field. A test passes
`t.Context()`. The only exception is test code with neither a caller context nor a `*testing.T`: `TestMain`,
test-only callbacks whose signature the test framework fixes, such as a `CheckDestroy` function, and a
test-only helper that such a callback calls to set up its context (a polling helper with a timeout).

```go
// ❌ Bad — the request ignores Terraform's cancellation, so Ctrl-C hangs on a slow server
func (c *Client) GetAgent(id string) (*Agent, error) {
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, c.url("agents", id), nil)
```

```go
// ✅ Good — cancelling the plan cancels the HTTP request
func (c *Client) GetAgent(ctx context.Context, id string) (*Agent, error) {
```

## 2. Many Parameters Become a Struct

Past four parameters, or when several share a type and can be swapped by mistake, take a named struct
instead. A request body type such as `CreateAgentRequest` already is that struct.

## 3. No Boolean Flags

A `bool` parameter that switches behaviour hides its meaning at the call site: `sync(ctx, id, true)`. Split
it into two functions, or use a named type.

## Checklist

- [ ] Every I/O function takes `ctx context.Context` first and passes it down
- [ ] No `context.Background()` below `main`, except in `TestMain`, test-framework callbacks with neither a caller context nor a `*testing.T`, and test-only helpers that set up the context for such a callback; tests pass `t.Context()`; no context stored in a struct
- [ ] No function takes more than four parameters or swappable same-type parameters
- [ ] No `bool` parameter switches behaviour

## References

- [go-naming](go-naming.md) - Related: Owns what the function and its parameters are called
