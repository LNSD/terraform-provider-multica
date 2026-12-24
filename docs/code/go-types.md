---
name: "go-types"
description: "Types that keep invalid input out: a type per kind of ID, named string types for fixed value sets, private fields behind constructors with a zero value that fails closed, strict requests and lenient responses, nil versus empty slices. Load when declaring an API type, a request or response, an ID, an enum-like value set, or building a slice the server or Terraform reads"
type: "core"
scope: "global"
---

# Types

## 1. One Type per Kind of ID

Every kind of object ID is its own defined type over `string`, so an agent ID cannot be passed where a
skill ID is expected. An ID that can name several kinds stays a `string` beside a typed field saying
which kind it is. Code converts to and from `string` only where a value enters or leaves Terraform.

```go
// ❌ Bad — both parameters are string; swapping them compiles and the server
// answers 404 for a widget that exists
func (s *WidgetsService) Attach(ctx context.Context, widgetID, gadgetID string) error
```

```go
// ✅ Good — the swap is a build error
type WidgetID string

func (s *WidgetsService) Attach(ctx context.Context, widgetID WidgetID, id GadgetID) error
```

## 2. Fixed Value Sets Are Named String Types

A field whose values come from a fixed list is a named string type, with one typed constant per value.
A constant is named after its type, or a shortening of it that stays unique in the package, followed by
the value, and each constant has a doc comment saying what the value means. Code outside the client
uses the constants, never the literal.

A named string type separates one domain from another and names its values; it does not restrict them,
since any string converts to it. Membership is still checked where input enters (a schema validator on the
attribute, see [tf-apply-safety §5](tf-apply-safety.md#5-what-the-server-would-reject-fails-the-plan)), and a decoded value outside the list is kept as is ([§4](#4-strict-in-lenient-out)).

```go
// ❌ Bad — the allowed values live in a comment, and a typo in a caller is
// sent to the server unnoticed
// Mode is "fast" or "safe".
Mode string `json:"mode"`
```

```go
// ✅ Good — the set is in the type system and each value is documented
// WidgetMode is how a widget runs.
type WidgetMode string

const (
	// WidgetModeFast skips the dry run.
	WidgetModeFast WidgetMode = "fast"
	// WidgetModeSafe runs a dry run first.
	WidgetModeSafe WidgetMode = "safe"
)
```

`iota` is only for a set that is never serialized, and its zero value means unknown, so a forgotten
assignment is not read as a real value.

A value set compared only against a framework `types.String` in `internal/resources` stays an untyped
constant or a `[]string`; where the client has the type, the list is built from its constants with
`string(...)`.

## 3. Values Whose Fields Must Agree Have Constructors

When some combinations of fields are invalid, the fields are private, each valid variant has a
constructor, and accessors read the fields. Go cannot forbid the zero value, so the zero value fails
closed: a request carrying it is refused with an error, and the type's doc comment says so.

```go
// ❌ Bad — Schedule{Kind: "cron"} with no expression compiles and reaches the server
type Schedule struct {
	Kind string
	Cron string
}
```

```go
// ✅ Good — only the constructors build a Schedule, CronSchedule refuses an
// empty expression, and Schedule{} is refused with ErrZeroSchedule before any
// request is sent
type Schedule struct {
	kind ScheduleKind
	cron string
}

func ManualSchedule() Schedule { return Schedule{kind: ScheduleManual} }

func CronSchedule(expression string) (Schedule, error) {
	if expression == "" {
		return Schedule{}, errors.New("cron schedule needs an expression")
	}
	return Schedule{kind: ScheduleCron, cron: expression}, nil
}
```

## 4. Strict In, Lenient Out

Validate a configured value before it goes into a request: the type cannot refuse a value outside its
set, so the check runs where input enters. A response type decodes what the server sent without
validating it, so a value a newer server adds still decodes and reaches the caller unchanged.

```go
// ❌ Bad — refusing an unknown status on decode breaks every read of an
// object a newer server reports in a state this provider does not know
func (s *WidgetStatus) UnmarshalJSON(data []byte) error { /* rejects unknown values */ }
```

```go
// ✅ Good — the named type decodes any string; validation happens on input
Status WidgetStatus `json:"status"`
```

## 5. Nil and Empty Mean Different Things

A nil slice encodes to `null`, an empty one to `[]`, and the framework turns a nil slice into a null
list or set. Write `[]T{}` only where the server or Terraform must see an empty collection, and say why
at that line or in the doc comment of the function that returns it. Elsewhere declare `var s []T`.

```go
// ❌ Bad — no one can tell whether the empty slice matters, so no one
// dares to change it
gadgets := []gadgetModel{}
```

```go
// ✅ Good — the reason is written where the choice is made
// Empty, not nil: a nil slice would make the list null in state.
state.Gadgets = []gadgetModel{}
```

A pointer field in a request means the value may be absent, and the endpoint's contract decides what
absent means. Where the server leaves an omitted field unchanged, the tag has `omitempty` and nil is
not sent. Where the request is the whole object and the server clears a field it receives as `null`, the
tag has no `omitempty` and nil clears the field. The request type's doc comment says which.

## Checklist

- [ ] Every ID of one kind has its own type; an ID that can name several kinds sits next to a field saying which
- [ ] Every fixed value set in the client is a named string type with documented constants
- [ ] Code outside the client names values through the client's constants
- [ ] Types with interdependent fields have private fields, constructors and a zero value that is refused
- [ ] Response types decode unknown values without error
- [ ] Every `[]T{}` says why the empty collection matters; other slices start nil

## References

- [go-naming](go-naming.md) - Related: Owns identifier naming in general
- [go-docs](go-docs.md) - Related: Owns doc comments on exported types and constants
- [principle-type-driven-design](principle-type-driven-design.md) - Foundation: When to use a type instead of a runtime check

## External References

- [Go Wiki — Go Code Review Comments: Declaring Empty Slices](https://go.dev/wiki/CodeReviewComments#declaring-empty-slices)
