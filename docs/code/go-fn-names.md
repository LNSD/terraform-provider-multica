---
name: "go-fn-names"
description: "Function names promise behaviour: is/has predicates, bare-noun accessors that cannot fail, a verb and ctx on every method that sends a request, New constructors and one constructor per variant. Load when naming a function or method, or adding a client method"
type: "core"
scope: "global"
---

# Function Names

## 1. Predicates Start with is or has

A predicate starts with `is` or `has` (`Is`/`Has` when exported), returns `bool`, does no I/O and changes
nothing. A caller reads it in a condition and expects nothing else to happen.

```go
// ✅ Good — reads as a question in an if, and asking it changes nothing
func isArchived(widget *client.Widget) bool
```

## 2. Accessors Are Bare Nouns

An accessor is named for what it returns, without `Get`, does no I/O and cannot fail: `Mode()`,
`WorkspaceID()`. A name without a verb promises a field read, so a caller calls it freely.

## 3. A Method That Sends a Request Has a Verb

A method that sends a request to the Multica API takes `ctx` and is named by a verb. Services use `Get`,
`List`, `Create`, `Update` and `Delete`; an operation that is none of these takes the server's word
(`Archive`, `Upload`). `Set<Thing>` replaces the named value; for a collection, the whole collection. `Update` changes only the
non-nil fields. The receiver's service already names the object, so `Widgets.Get`, never
`Widgets.GetWidget`; a sub-resource is named after the verb, as in `Widgets.GetLabels`.

```go
// ❌ Bad — reads like a field, but it is a network round trip that can fail
func (s *WidgetsService) Labels(ctx context.Context, id WidgetID) (map[string]string, error)
```

```go
// ✅ Good — the verb says a request goes out
func (s *WidgetsService) GetLabels(ctx context.Context, id WidgetID) (map[string]string, error)
```

## 4. Constructors Are New, One per Variant

A constructor is named for one of three cases, and returns `(T, error)` when it validates its input:

- An ordinary constructor is `New<Type>`, or `New` when the package exports one main type.
- An unexported constructor that builds a framework model from a client value is `new<Object>Model`.
- A closed set of variants gets one constructor per variant, named after the variant without `New`,
  instead of one constructor with a kind argument, so an invalid kind cannot be written.

```go
// ❌ Bad — any string compiles, so a typo is found only at run time
func NewVisibility(kind string) (Visibility, error)
```

```go
// ✅ Good — each variant is its own function, so only valid ones can be written
func PrivateVisibility() Visibility
func SharedVisibility(first TeamID, more ...TeamID) Visibility
```

## Checklist

- [ ] Every predicate starts with `is`/`has`, returns `bool`, does no I/O and changes nothing
- [ ] Every accessor is a bare noun without `Get`, does no I/O and cannot fail
- [ ] Every method that sends a request takes `ctx` and is named by a verb, without repeating its service's object
- [ ] Constructors are `New`/`New<Type>`, `new<Object>Model` for a framework model, or one `<Variant><Type>` per variant of a closed set; they return an error when they validate

## References

- [go-naming](go-naming.md) - Extends: Owns the spelling of every name
- [go-fn-params](go-fn-params.md) - Related: Owns the parameters, including `ctx`
- [go-fn-conv](go-fn-conv.md) - Related: Owns the names of conversion helpers

## External References

- [Google Go Style Guide — Getters](https://google.github.io/styleguide/go/decisions#getters)
- [Google Go Best Practices — Function names](https://google.github.io/styleguide/go/best-practices#naming-conventions)
