---
name: "go-fmt"
description: "Formatting and static checks: gofmt on every file, go vet clean, no hand-aligned code fighting gofmt, early returns instead of else after return. Load when formatting Go code or before committing"
type: "core"
scope: "global"
---

# Formatting and Vet

## 1. gofmt and go vet Are the Law

Every `.go` file is formatted by `gofmt` (`just go-fmt`), and `go vet ./...` reports nothing. Nobody argues
style that `gofmt` decides, and no code is hand-aligned in a way `gofmt` would undo.

## 2. Return Early, Keep the Happy Path Left

Handle the error or the special case first and return; the normal path continues at the left margin.
No `else` after a branch that returns.

```go
// ❌ Bad — the normal path is nested, and grows a level with each check
if err == nil {
	state := toModel(agent)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
} else {
	resp.Diagnostics.AddError("Unable to read agent", err.Error())
}
```

```go
// ✅ Good — the error exits, the normal path reads straight down
if err != nil {
	resp.Diagnostics.AddError("Unable to read agent", err.Error())
	return
}
state := toModel(agent)
resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
```

## Checklist

- [ ] `gofmt -l .` lists nothing
- [ ] `go vet ./...` is clean
- [ ] Special cases return early; no `else` after `return`

## References

- [go-errors](go-errors.md) - Related: Owns what the early-returned error branch does
- [principle-readability](principle-readability.md) - Foundation: Code that reads top to bottom
