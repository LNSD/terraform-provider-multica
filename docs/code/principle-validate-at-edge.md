---
name: "principle-validate-at-edge"
description: "Validate untrusted input once, where it enters: configuration in ValidateConfig, outgoing values in their type's constructor, server responses decoded as sent. Load when adding a resource attribute, a client request type or a check on input"
type: "principle"
scope: "global"
---

# Validate at the Edge (Check Input Once, Where It Enters)

## Rule

Check untrusted input once, at the point where it enters the provider, and trust it everywhere after.

- **Configuration** written by the user is checked where it enters: a rule on one attribute is a schema
  validator, a rule across attributes is in `ValidateConfig`. A bad value fails at plan time with a
  diagnostic on its attribute.
- **Values with an invariant** (a safe file path, an ID pair that must match) get a type whose constructor
  checks it. A function that takes the type does not check it again, and the type rejects its own zero
  value where it is used. A plain value such as a color string stays a string once `ValidateConfig` has
  checked it.
- **Server responses** are decoded as sent. The server is the authority on its own data; the client does
  not re-validate a field it received.

Terraform carries only raw values from `ValidateConfig` to `Create`, so both may call the same
constructor: the first for an early diagnostic on the attribute, the second to build the typed request.
That is one check, written once, not two.

A violation is recognizable when the same condition is written in two places, when a CRUD method checks
configuration that `ValidateConfig` could have rejected, or when a function re-checks a parameter whose
type already guarantees it.

## Examples

1. **Reject a bad attribute at plan time, not in Create**

```go
// ❌ Bad — the user learns of the bad value only after apply has started,
// and Update needs the same check again
func (r *widgetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan widgetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if plan.Size.ValueInt64() < 1 {
		resp.Diagnostics.AddError("Invalid size", "size must be at least 1")
		return
	}
	// ...
}
```

```go
// ✅ Good — checked once, at plan time, on the attribute; Create and Update trust it
func (r *widgetResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config widgetModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if !config.Size.IsNull() && !config.Size.IsUnknown() && config.Size.ValueInt64() < 1 {
		resp.Diagnostics.AddAttributeError(path.Root("size"), "Invalid size", "size must be at least 1")
	}
}
```

2. **Let the constructor be the only check on an outgoing value**

```go
// ❌ Bad — every caller of Upload must remember the check, and Upload repeats it
func (s *WidgetsService) Upload(ctx context.Context, name string) error {
	if strings.Contains(name, "..") {
		return errors.New("unsafe name")
	}
	// ...
}
```

```go
// ✅ Good — the check lives in NewWidgetName. The field is private, so a
// caller cannot set an unchecked value; the zero value WidgetName{} is
// rejected where the name is used
type WidgetName struct{ value string }

// NewWidgetName returns name as a WidgetName, or an error if it is unsafe.
func NewWidgetName(name string) (WidgetName, error) {
	if name == "" || strings.Contains(name, "..") {
		return WidgetName{}, fmt.Errorf("widget name %q: %w", name, ErrUnsafeWidgetName)
	}
	return WidgetName{value: name}, nil
}

func (s *WidgetsService) Upload(ctx context.Context, name WidgetName) error {
	if name == (WidgetName{}) {
		return ErrUnsafeWidgetName
	}
	// ...
}
```

3. **Decode a response as the server sent it**

```go
// ❌ Bad — the client second-guesses the server, and breaks the day the
// server adds a status this list does not know
if w.Status != "active" && w.Status != "archived" {
	return nil, fmt.Errorf("unexpected widget status %q", w.Status)
}
```

```go
// ✅ Good — the response is decoded and returned; the resource stores what
// the server reported
var w Widget
if err := c.do(ctx, http.MethodGet, "/api/widgets/"+string(id), nil, &w); err != nil {
	return nil, fmt.Errorf("get widget: %w", err)
}
return &w, nil
```

## Why It Matters

A check repeated in several places drifts: one copy is updated and the others are not, and the same input
is accepted on one path and rejected on another. A check made late, in `Create` or `Update`, turns a plan
that looked valid into a half-applied change. A check on server data makes the provider fail against a
newer Multica release that it could otherwise have handled.

## Pragmatism Caveat

Some conditions can only be checked once values are known: an attribute that is unknown at plan time is
checked again where it becomes known, and a check that depends on server state (a name already taken)
belongs where that state is read. A response field the provider cannot work without may be checked for
presence where it is used. Say why in a comment at that spot. An undocumented violation is always wrong.

## Checklist

- [ ] Every check on user configuration is in `ValidateConfig` or a schema validator, not in a CRUD method
- [ ] Every value with an invariant has a type whose constructor checks it; `ValidateConfig` and request building may both call that constructor
- [ ] No condition is written twice, and no function re-checks a parameter its type already guarantees
- [ ] No response field is validated beyond decoding, unless a comment says why

## References

- [principle-symmetry](principle-symmetry.md) - Related: every resource validates the same way
