---
name: "go-errors"
description: "Handling returned errors: check every error, no panic in provider code, errors.Is/errors.As instead of string matching, a comment justifying every discarded error. Load when handling an error a call returned"
type: "core"
scope: "global"
---

# Error Handling

## 1. Check Every Error, Never Panic

Every returned `error` is checked on the line after the call. Provider code never calls `panic`, and calls a
`Must*` helper only on inputs fixed in the source and known to be valid, so it cannot fail at run time: no
argument comes from configuration, state or the API. Fixed inputs include literals, constants, framework type
descriptors such as `types.StringType`, and package-level attribute type maps that are never modified. a panic
inside a provider RPC crashes the plugin, and Terraform reports a stack trace instead of a diagnostic.

```go
// ❌ Bad — a malformed server URL from the environment crashes the plugin mid-plan
base := must(url.Parse(serverURL))
```

```go
// ✅ Good — every input is fixed in the source and valid, so the helper cannot panic
tags := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("terraform")})
```

```go
// ✅ Good — the user gets a diagnostic naming the setting
base, err := url.Parse(serverURL)
if err != nil {
	resp.Diagnostics.AddAttributeError(path.Root("server_url"), "Invalid server_url", err.Error())
	return
}
```

## 2. Inspect Errors by Identity, Not Text

Branch on an error with `errors.Is` for a sentinel and `errors.As` for a type. Never compare
`err.Error()` or match a substring: the message is for humans and changes freely.

```go
// ❌ Bad — breaks the day the client rewords its message
if strings.Contains(err.Error(), "not found") {
```

```go
// ✅ Good — survives any wrapping and any rewording
if errors.Is(err, client.ErrNotFound) {
```

## 3. A Discarded Error Carries a Justification

Assigning an error to `_` needs a `//` comment on the line above saying why ignoring it is safe. An
unexplained `_ =` reads as an oversight, and usually is one.

```go
// ✅ Good — the reason a failure cannot matter is stated where the error is dropped
// The body was fully read; a close error on a response body leaks nothing.
_ = resp.Body.Close()
```

## 4. Test Code Exception

Tests may stop on an error with `t.Fatal` and may use `Must*` helpers; a test failing loudly is the intent.

## Checklist

- [ ] Every returned error is checked (`errcheck`)
- [ ] No `panic` in provider code, and `Must*` only on inputs fixed in the source and known to be valid
- [ ] Errors are branched on with `errors.Is` / `errors.As`, never by message text (`errorlint`)
- [ ] Every `_ =` on an error has a comment saying why it is safe

## References

- [principle-readability](principle-readability.md) - Foundation: One checked step per line
