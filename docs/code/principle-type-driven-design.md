---
name: "principle-type-driven-design"
description: "Type-driven design: make invalid input unrepresentable with a type instead of checking it at run time, and when a runtime check is still the right tool. Load when designing an API type, a request body, a function signature, or deciding between a type and a validation"
type: "principle"
scope: "global"
---

# Type-Driven Design (Make Invalid States Unrepresentable)

## Rule

When a value can be wrong in a way the compiler could catch, give it a type that cannot hold the wrong
value, instead of checking it at run time in every place that uses it. Check once, where untyped input
enters (a Terraform configuration, a server response), and pass the typed value on.

Reach for a type when:

- two values share a representation but must not be mixed (two kinds of ID);
- a value comes from a fixed list;
- some combinations of fields are invalid together.

Keep a runtime check when the rule depends on data the compiler cannot see: lengths, patterns, values
that only the server knows, or input still in a framework type.

A violation is recognizable when the same validation appears in more than one function, when a comment
lists the values a `string` may hold, or when a function's first lines reject argument combinations its
signature allows.

## Examples

1. **A value set in a comment versus in a type**

```go
// ❌ Bad — every caller must remember the list; a typo reaches the server
// and comes back as a 400 at apply time
// Priority is one of "low", "high".
func (s *WidgetsService) SetPriority(ctx context.Context, id WidgetID, priority string) error
```

```go
// ✅ Good — the signature says which domain it takes and the values have names;
// a configured value is checked against the list once, where it enters
func (s *WidgetsService) SetPriority(ctx context.Context, id WidgetID, priority WidgetPriority) error
```

2. **Fields that must agree**

```go
// ❌ Bad — every function that takes a Schedule checks the same pair of fields
if schedule.Kind == "cron" && schedule.Cron == "" {
	return fmt.Errorf("cron schedule without expression")
}
```

```go
// ✅ Good — CronSchedule is the only way to get a cron schedule and refuses an
// empty expression, so the check runs once and no caller repeats it
schedule, err := client.CronSchedule(plan.Cron.ValueString())
if err != nil {
	resp.Diagnostics.AddAttributeError(path.Root("cron"), "Invalid schedule", err.Error())
	return
}
```

## Why It Matters

A runtime check protects only the path that remembers to run it; a type protects every path, including
the ones written next year. Typed values also document themselves: a signature taking `WidgetID` and
`WidgetPriority` says what it needs, where two strings say nothing. Tests shrink too, because a case the
compiler rejects needs no test.

## Pragmatism Caveat

A type is not worth it when the constraint is cheap to check once and is checked in one place, when the
value only passes through between Terraform and the server, or when the framework hands the value over
as `types.String` and converting it would only move the check. Say in a comment why a value that looks
like it deserves a type has none. An undocumented violation is always wrong.

## Checklist

- [ ] No two kinds of ID share a type
- [ ] No comment lists the values a `string` may hold where a named type could
- [ ] Values whose fields must agree can only be built through constructors
- [ ] Each validation runs once, where untyped input enters

## References

- [principle-readability](principle-readability.md) - Related: A type must not cost more reading than the check it replaces

## External References

- [Alexis King — Parse, don't validate](https://lexi-lambda.github.io/blog/2019/11/05/parse-don-t-validate/)
