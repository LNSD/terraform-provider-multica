---
name: "go-errors-wrap"
description: "Returning errors: wrap with fmt.Errorf and %w adding what was being done, sentinel errors declared as package vars, lowercase messages without punctuation, report once at the diagnostic boundary. Load when returning, wrapping or declaring an error"
type: "core"
scope: "global"
---

# Error Wrapping and Declaration

## 1. Wrap With What Was Being Done

When returning an error from a call, wrap it with `fmt.Errorf("<what was being done>: %w", err)`. The
context names the operation and its subject, not the word "error" or "failed". Use `%w`, never `%v`, so
`errors.Is` still sees the cause.

```go
// ❌ Bad — "404 Not Found" reaches the user with no hint of which call made it
return nil, err
```

```go
// ✅ Good — reads as a chain: getting agent abc: GET /api/agents/abc: 404 Not Found
return nil, fmt.Errorf("getting agent %s: %w", id, err)
```

## 2. Messages Are Lowercase Fragments

An error string starts lowercase and ends without punctuation, because it is composed into a longer chain.
Capitals and full stops belong to diagnostics, which are sentences a user reads.

## 3. Sentinels and Types Are Declared Once

An error a caller must recognise is an exported package variable named `Err<Condition>`, created with
`errors.New`, or a type named `<Condition>Error` when it carries data. Declare it in the package that
returns it, beside the function that returns it first.

```go
// ✅ Good — callers branch on it with errors.Is, whatever wraps it
var ErrNotFound = errors.New("not found")
```

## 4. Report Once, at the Boundary

Inside `internal/client` and helpers, return errors; never log them and return them too. The resource or
provider method that receives the error turns it into exactly one diagnostic.

## Checklist

- [ ] Returned errors are wrapped with `fmt.Errorf("...: %w", err)` naming the operation
- [ ] Error strings are lowercase and unpunctuated
- [ ] Recognisable errors are `Err<Condition>` vars or `<Condition>Error` types in the package returning them
- [ ] An error is either returned or reported, never both

## References

- [go-errors](go-errors.md) - Extends: Owns how a returned error is inspected and handled
