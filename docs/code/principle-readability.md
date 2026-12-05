---
name: "principle-readability"
description: "Readability over cleverness: obvious constructs, no abstraction to save lines, a comment where code must be subtle. Load when writing, refactoring or reviewing any Go code"
type: "principle"
scope: "global"
---

# Readability Over Cleverness (Code Is Written for Humans)

## Rule

Write code that someone who does not already know the design can follow from top to bottom. This rule
outranks every other code rule; when they conflict, readability wins.

- Prefer the obvious construct over the compact one, even when the compact one is more idiomatic.
- Do not introduce an abstraction, a generic or a closure parameter to save a few lines.
- When something genuinely must be subtle, say why in a comment at that spot.

A violation is recognizable when explaining a function takes longer than reading two plain versions of it,
or when a reader has to jump to a helper to learn what one line does. Shorter but harder to explain is a
regression.

## Examples

1. **Map plan values to a request body with plain statements**

```go
// ❌ Bad — a generic helper and a closure save four lines, and every reader now
// has to leave the function to learn what one assignment does
func setIfKnown[T any](v types.String, set func(string) T) {
	if !v.IsNull() && !v.IsUnknown() {
		set(v.ValueString())
	}
}

setIfKnown(plan.Description, func(s string) any { body.Description = s; return nil })
```

```go
// ✅ Good — the condition and the assignment are on the page where they matter
if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
	body.Description = plan.Description.ValueString()
}
```

2. **Name a step instead of chaining it**

```go
// ❌ Bad — three operations in one expression; a failure names none of them
return diags.Append(resp.State.Set(ctx, toModel(must(r.client.GetWidget(ctx, id))))...)
```

```go
// ✅ Good — each step reads, fails and reports on its own line
widget, err := r.client.GetWidget(ctx, id)
if err != nil {
	resp.Diagnostics.AddError("Reading widget failed", err.Error())
	return
}
state := toModel(widget)
resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
```

## Why It Matters

Code is read far more often than it is written, and in this repository it is read by people and agents
who arrive at one resource without the rest of the design in their head. A compact construct makes every
later change an archaeology session, and bugs hide in the lines nobody could follow.

## Pragmatism Caveat

A subtle construct is acceptable when the obvious one is wrong, for example to work around a quirk of the
Terraform Plugin Framework or the Multica API. Explain why in a comment at that spot. An undocumented
violation is always wrong.

## Checklist

- [ ] A reader new to the design can follow each function top to bottom
- [ ] No generic, closure parameter or helper exists only to save lines
- [ ] Every intentionally subtle construct carries a comment saying why
- [ ] No change made the code shorter but harder to explain
