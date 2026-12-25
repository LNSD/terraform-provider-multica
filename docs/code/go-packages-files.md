---
name: "go-packages-files"
description: "Files inside a package: <object>.go, <object>_<facet>.go, doc.go and <package>.go, and the fixed order of declarations in a resource, data source and client file, helpers below their caller. Load when adding a file, a declaration or a helper to a package, or splitting a file"
type: "core"
scope: "global"
---

# File Names and Declaration Order

## 1. A File Is Named by What It Holds

| File | Holds |
|------|-------|
| `<object>.go` | One API object, resource or data source: `agent.go`, `labels.go` |
| `<object>_<facet>.go` | A part of that object that stands alone: `agent_env.go`, `agent_permission.go` |
| `doc.go` | Only the package comment, when it is long |
| `<package>.go` | Helpers that two or more objects of the package share: `resources.go` |

Two resources that are one Go type under two names share a file named for what they have in common:
`label_attachment.go` holds `multica_agent_label` and `multica_skill_label`. `doc.go` always means the package
comment, so the object `doc` lives in `docs.go`.

Split a file into a facet when a reader of the object does not need that part to follow the rest. A
facet file keeps the object's prefix, so the two list together.

## 2. Resource and Data Source Files Have One Order

Declarations follow this order, top to bottom:

1. Constants, then package variables.
2. Interface assertions (`var _ resource.ResourceWithConfigure = ...`).
3. The constructor (`NewAgentResource`).
4. The type, then its model, then each nested element model followed by its object type variable.
5. Framework methods in lifecycle order: `Metadata`, `Schema`, `IdentitySchema`, `Configure`, `ValidateConfig`, `ModifyPlan`,
   `Create`, `Read`, `Update`, `Delete`, `ImportState`, or `Read` alone in a data source.
6. Helpers.

```go
// ❌ Bad — a helper between two lifecycle methods; a reader looking for
// Delete has to scroll past code that Delete never calls
func (r *labelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {}

func labelColor(value types.String) string { return value.ValueString() }

func (r *labelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {}
```

```go
// ✅ Good — the methods read in lifecycle order; helpers follow them
func (r *labelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {}

func (r *labelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {}

func labelColor(value types.String) string { return value.ValueString() }
```

## 3. Client Object Files Have One Order

A client file for an API object follows this order:

1. Package constants, then the `<Field>Since` release variables, then named value types with their
   constants.
2. The response types, each followed by its methods and by the value types only it uses.
3. Request types, the create request before the update request, and unexported wire bodies.
4. The service type, then its path helper (`agentPath`).
5. Endpoint methods.
6. Helpers.

## 4. A Helper Lives at the Scope It Serves

A helper that serves one facet of an object lives in that facet's file (`validatePermissionConfig`), even
when its caller is in `<object>.go`. A helper that serves the object as a whole, or several of its facets,
lives in `<object>.go` (`agentPath`). A helper that serves two objects lives in `<package>.go`. Inside its
file, a helper goes where §2 and §3 place helpers.

## Checklist

- [ ] Each file is `<object>.go`, `<object>_<facet>.go`, `doc.go` or `<package>.go`
- [ ] Resource and data source files follow constants, variables, assertions, constructor, type, model, lifecycle methods, helpers
- [ ] Framework methods appear in lifecycle order
- [ ] Client object files follow constants and value types, responses, requests, service, path helper, methods, helpers
- [ ] A helper lives in its facet, its object's file, or `<package>.go`, by the scope it serves

## References

- [go-packages](go-packages.md) - Extends: Owns which package a file belongs in
- [go-docs-godoc](go-docs-godoc.md) - Related: Owns the doc comments on these declarations
- [principle-readability](principle-readability.md) - Foundation: A layout a newcomer can predict
