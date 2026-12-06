---
name: "go-fn-conv"
description: "Conversions between framework model, client type and wire: apply<Object> and <attr>Value helpers, a typed ID bound once per method, a stated bound before every narrowing integer conversion. Load when converting between a model and a client type, or converting an ID or integer"
type: "core"
scope: "global"
---

# Conversions

## 1. Conversion Helpers Are Named by Direction

A resource converts between the framework model and the client type with helpers named for what they do:

- `apply<Object>(model, object)` copies a server response onto an existing model.
- `<attr>Value(current, server)` returns the framework value of one attribute that needs reconciling
  between what the user wrote and what the server returned.

```go
// ✅ Good — the name says which way the data flows and what it touches
func applyWidget(ctx context.Context, model *widgetModel, widget *client.Widget) diag.Diagnostics
func specValue(current types.String, returned json.RawMessage) types.String
```

## 2. A String Becomes a Typed ID Once

Convert a framework string into a typed ID once, after the plan or state is decoded and in the scope that
uses it, and bind it to a local. Every later call reuses the local, so the conversion cannot drift between
calls; an ID needed only in one branch is converted inside that branch.

```go
// ✅ Good — one conversion, reused by every call below it
id := client.WidgetID(state.ID.ValueString())
```

## 3. A Narrowing Conversion Names Its Bound

An integer conversion that narrows, such as `int64` to `int32`, is preceded by a bound the value cannot
exceed, a validator or a check, and a comment at the conversion names that bound. Without one, an
out-of-range value wraps silently and the server stores a different number.

```go
// ✅ Good — the bound is stated where a reader of the conversion looks for it
// The schema validator holds the value between 1 and 100, so it fits in int32.
replicas := int32(plan.Replicas.ValueInt64())
```

## Checklist

- [ ] Model conversions are named `apply<Object>` or `<attr>Value`; a fresh model is built by a constructor ([go-fn-names](go-fn-names.md))
- [ ] Each typed ID is converted once, in the scope that uses it, and bound to a local
- [ ] Every narrowing integer conversion follows a bound and a comment naming it

## References

- [go-fn-names](go-fn-names.md) - Extends: Owns function names in general
