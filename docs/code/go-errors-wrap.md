---
name: "go-errors-wrap"
description: "Returning errors: wrap with fmt.Errorf and %w adding the operation and its subject, sentinel errors declared as package vars, lowercase messages without punctuation, report once at the diagnostic boundary. Load when returning, wrapping or declaring an error"
type: "core"
scope: "global"
---

# Error Wrapping and Declaration

## 1. Wrap With What Was Being Done

When returning an error from a call, wrap it with `fmt.Errorf("<operation>: %w", err)`. The
context names the operation and its subject: a bare verb and its subject (`get agent`), or a label such as
the request's `METHOD /path`, not the word "error" or "failed". Use `%w`, never `%v`, so
`errors.Is` still sees the cause.

```go
// ❌ Bad — "404 Not Found" reaches the user with no hint of which call made it
return nil, err
```

```go
// ✅ Good — reads as a chain: archive label "bug": POST /api/labels/bug/archive: 404 Not Found
return fmt.Errorf("archive label %q: %w", id, err)
```

## 2. Error Text Is a Lowercase Fragment

An error string is a fragment that will be composed into a longer chain, so:

- It starts lowercase, unless it starts with an exported name, an initialism or a proper noun (`HTTP`, `ID`, `Multica`).
- It ends without punctuation and holds no newline.
- Wrapping context led by a verb uses the bare verb and its subject (`get agent`, `decode response`), never
  `failed to`, `error` or `could not`: every level would repeat them, and the chain already says it failed.
- Values are quoted with `%q` when they are strings a user typed, so an empty or spaced value stays visible.

```go
// ❌ Bad — capitalized, punctuated, and repeated at every level:
// "Failed to create agent: failed to send request: error: Post ...: EOF."
return fmt.Errorf("Failed to create agent: %w.", err)
```

```go
// ✅ Good — the chain reads cleanly: create agent "reviewer": send request: Post ...: EOF
return fmt.Errorf("create agent %q: %w", name, err)
```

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
provider method that receives the error turns it into exactly one diagnostic, written as [tf-diagnostics](tf-diagnostics.md) says.

## Checklist

- [ ] Returned errors are wrapped with `fmt.Errorf("...: %w", err)` naming the operation; verb-led context uses the bare verb (`%w`: `errorlint`)
- [ ] Error strings are lowercase fragments: no trailing punctuation, no `failed to`/`error` prefix, user strings quoted with `%q`
- [ ] Recognisable errors are `Err<Condition>` vars or `<Condition>Error` types in the package returning them (`errname`)
- [ ] An error is either returned or reported, never both

## References

- [go-errors](go-errors.md) - Extends: Owns how a returned error is inspected and handled

## External References

- [Go Wiki — Go Code Review Comments: Error Strings](https://go.dev/wiki/CodeReviewComments#error-strings)
- [Uber Go Style Guide — Error Wrapping](https://github.com/uber-go/guide/blob/master/style.md)
