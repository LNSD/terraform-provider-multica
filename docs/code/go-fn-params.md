---
name: "go-fn-params"
description: "Function parameters: context.Context first and named ctx, never stored in a struct, a parameter struct past four parameters, no bool flag parameters, pointer receivers for state, id for the object and <parent>ID for its parent, _ for unused parameters, first/more for at least one. Load when declaring a function, adding a ctx parameter, or a signature grows"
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

## 4. Receivers Are Pointers for State, Values for Small Values

A type that holds a client or state takes a pointer receiver; a small immutable value type, such as a
visibility or a file path, takes a value receiver, and so does a response type of the client. One type
uses one kind, except `UnmarshalJSON`, which needs a pointer to write the value.

## 5. Unused Parameters Are _

A parameter a function must accept but does not read, because an interface or callback fixes the
signature, is named `_`.

```go
// ✅ Good — the callback type fixes the parameter, and _ says it is ignored on purpose
func checkWidgetsDestroyed(_ *terraform.State) error {
```

## 6. At Least One Is first, more

A function that needs at least one value takes `first T, more ...T`, so calling it with none does not
compile.

```go
// ✅ Good — SharedVisibility() with no team does not compile
func SharedVisibility(first TeamID, more ...TeamID) Visibility
```

## 7. id Is the Object, a Parent Is Named

In a client method, `id` is the ID of the object the method acts on. The ID of the object that holds it
is named after its kind and comes first, also when the method acts on the whole collection.

```go
// ✅ Good — no reader takes the widget's ID for the gadget's
func (s *WidgetsService) ListGadgets(ctx context.Context, widgetID WidgetID) ([]Gadget, error)
func (s *WidgetsService) DeleteGadget(ctx context.Context, widgetID WidgetID, id GadgetID) error
```

## Checklist

- [ ] Every I/O function takes `ctx context.Context` first and passes it down (passing down: `contextcheck`)
- [ ] No `context.Background()` below `main`, except in `TestMain`, test-framework callbacks with neither a caller context nor a `*testing.T`, and test-only helpers that set up the context for such a callback; tests pass `t.Context()`; no context stored in a struct (`containedctx`)
- [ ] No function takes more than four parameters or swappable same-type parameters
- [ ] No `bool` parameter switches behaviour
- [ ] Types holding a client or state use pointer receivers, small values and response types use value receivers
- [ ] One receiver kind per type except `UnmarshalJSON` (`recvcheck`)
- [ ] An unused parameter is `_`
- [ ] "At least one" is `first T, more ...T`
- [ ] `id` is the object a client method acts on; its parent is `<parent>ID` and comes first

## References

- [go-naming](go-naming.md) - Related: Owns what the function and its parameters are called
