---
name: "principle-information-hiding"
description: "Information hiding: a name is unexported unless another package uses it, a field is private unless a caller must set it. Load when adding or exporting a type, function, constant, variable or struct field"
type: "principle"
scope: "global"
---

# Information Hiding (Export Only What Another Package Uses)

## Rule

Keep every name as private as its readers allow.

- A type, function, constant or variable is unexported unless code in another package uses it.
- A struct field is unexported unless a caller must set or read it.
- A name another package reaches through an exported API it uses counts as used: the type of an exported
  field or of a return value that callers rely on, and the values of that type. An error type or sentinel
  counts only when a caller matches it with `errors.Is` or `errors.As`, or its doc comment names the caller
  use it supports.
- A name kept exported for a planned use says so in its doc comment.

A violation is recognizable when an exported name has no reader outside its package and its doc comment
gives no reason, or when a caller sets a field it should not be able to touch.

## Examples

1. **Do not export what only the package uses**

```go
// ❌ Bad — nothing outside the package names WidgetModel, yet every package
// can now build one and depend on its fields
// WidgetModel maps the widget resource schema.
type WidgetModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}
```

```go
// ✅ Good — the model is an implementation detail of the resource
// widgetModel maps the widget resource schema.
type widgetModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}
```

2. **Keep a field private when the constructor sets it**

```go
// ❌ Bad — any caller can swap or clear the client of a live service
type WidgetsService struct {
	Client *Client
}
```

```go
// ✅ Good — the client is set by New and nothing outside the package can
// change it. A WidgetsService{} built by hand has a nil client; callers get
// the service from Client.Widgets instead of building one
type WidgetsService struct {
	client *Client
}
```

3. **Say why a name is exported before its first reader exists**

```go
// ✅ Good — the reason is on the declaration, so a later audit keeps it
// CheckWidgetVersion places v in the supported range.
//
// Exported for the provider, which is to warn at Configure when the server
// is outside that range; nothing outside this package calls it yet.
func CheckWidgetVersion(v string) Compatibility {
	// ...
}
```

## Why It Matters

Every exported name is a promise to the rest of the code base: renaming or removing it means finding and
changing every reader. A name exported by habit makes a package's surface larger than what is used, so a
reader cannot tell the API from the implementation, and a field anyone can set is a field anyone can set
wrong.

## Pragmatism Caveat

A framework may require an exported name, for example a method that implements an interface or a field
read by reflection (`tfsdk` and `json` tags need exported fields). Such names need no comment. Any other
exported name with no reader outside its package needs a doc comment saying why. An undocumented violation
is always wrong.

## Checklist

- [ ] Every new exported type, function, constant and variable has a reader in another package, or a doc comment saying why
- [ ] Every exported struct field is one a caller must set or read, or one a framework reads by reflection
- [ ] No exported field lets a caller build a value its constructor would refuse
- [ ] A name that lost its last outside reader in this change is unexported

## References

- [principle-symmetry](principle-symmetry.md) - Related: sibling types expose the same surface
