---
name: "principle-symmetry"
description: "Symmetry: the same idea is written the same way, so sibling resources, services and helpers read alike and a difference means something. Load when adding a resource, data source, client service or helper that has a sibling"
type: "principle"
scope: "global"
---

# Symmetry (The Same Idea, Written the Same Way)

## Rule

Write the same idea the same way everywhere it appears.

- Sibling resources, data sources and client services follow the same layout, method order, names and
  error messages, so a new one can be written by copying an old one.
- Sibling helpers that do the same job for different objects match in name pattern, signature and order of
  fields.
- When two siblings must differ, the difference is deliberate, and a comment at that spot says why.

A violation is recognizable when two siblings do the same thing in different ways, or when a reader
comparing them cannot tell whether a difference is a bug or a requirement.

## Examples

1. **Handle a vanished object the same way in every Read**

```go
// ❌ Bad — one resource drops a deleted object from state, its sibling fails;
// a reader cannot tell which behaviour is intended
// widget.go
if isNotFound(err) {
	resp.State.RemoveResource(ctx)
	return
}

// gadget.go
if err != nil {
	resp.Diagnostics.AddError("Unable to read gadget", err.Error())
	return
}
```

```go
// ✅ Good — both resources follow the same pattern, so either can be the model for the next
// widget.go
if isNotFound(err) {
	resp.State.RemoveResource(ctx)
	return
}

// gadget.go
if isNotFound(err) {
	resp.State.RemoveResource(ctx)
	return
}
```

2. **Give sibling helpers the same shape**

Two resources each copy a server response into their state model.

```go
// ❌ Bad — the same job with different names, argument orders and styles;
// a reader has to check whether the difference matters
func applyWidget(model *widgetModel, widget *client.Widget) { /* ... */ }
func gadgetToState(gadget *client.Gadget) gadgetModel        { /* ... */ }
```

```go
// ✅ Good — one name pattern, one signature, fields copied in schema order
func applyWidget(model *widgetModel, widget *client.Widget) { /* ... */ }
func applyGadget(model *gadgetModel, gadget *client.Gadget) { /* ... */ }
```

## Why It Matters

When siblings read alike, a reader who knows one knows them all, a new resource is written from an old one
without rediscovering the framework, and a fix found in one is easy to apply to the rest. When they drift,
every difference has to be investigated, and a real bug hides among the accidental ones.

## Pragmatism Caveat

Siblings differ where the API differs: an endpoint with no update, an object that cannot be deleted, a
field only one of them has. Follow the shared pattern everywhere else and say why the difference exists in
a comment at that spot. Changing one sibling to a better pattern is fine when the change says the others
are to follow. An undocumented violation is always wrong.

## Checklist

- [ ] A new resource, data source or service follows the layout and method order of its siblings
- [ ] Errors, not-found handling and diagnostics are worded and handled as in its siblings
- [ ] Sibling helpers match in name pattern, signature and field order
- [ ] Every deliberate difference from a sibling carries a comment saying why

## References

- [principle-readability](principle-readability.md) - Related: symmetry makes code readable by comparison
- [principle-information-hiding](principle-information-hiding.md) - Related: siblings expose the same surface
