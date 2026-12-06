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
create `context.Background()` below `main`, and never store a context in a struct field.

Tests pass `t.Context()`, which is cancelled when the test ends. A function the test framework calls without
a `*testing.T`, such as `TestMain` or a `CheckDestroy` function, is the one place a test may create
`context.Background()`.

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
- [ ] No `context.Background()` below `main`, no context stored in a struct; tests pass `t.Context()`
- [ ] No function takes more than four parameters or swappable same-type parameters
- [ ] No `bool` parameter switches behaviour

## References

- [go-naming](go-naming.md) - Related: Owns what the function and its parameters are called
