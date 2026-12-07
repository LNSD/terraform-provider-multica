---
name: "tf-resources"
description: "Resource import with ImportState and resource identity, and drift handling when Read gets a 404. Load when adding or changing a resource, or its Read, ImportState or identity"
type: "core"
scope: "global"
---

# Resource Import and Drift

**MANDATORY for ALL resources in the project**

## 1. Every Resource Implements Import

Every resource implements `resource.ResourceWithImportState`, so a Multica object created outside Terraform
can be brought under management. The import identifier is the identifier the Multica API returns for the
object; `Read` fills in everything else.

```go
// ❌ Bad — no ImportState, so an existing agent can only be managed by deleting
// and recreating it, which loses its run history
var _ resource.Resource = &widgetResource{}
```

```go
// ✅ Good — the API identifier is the import ID; Read completes the state
var _ resource.ResourceWithImportState = &widgetResource{}
```

## 2. Every Resource Has an Identity

Every resource implements `resource.ResourceWithIdentity`, so it can be imported with an `import` block's
`identity` as well as with an ID string. The identity holds the IDs that name the object: `id` for an object
with its own ID (`idIdentity` and `idIdentitySchema` in `resources.go`), and one attribute per ID for an
object named by several. `ImportState` accepts both forms. A composite import ID joins its parts with `/`,
in the order the identity lists them. Create, Read and Update set the identity next to every `State.Set`,
because the framework rejects a response without one.

```go
// ❌ Bad — the identity is declared but only Create sets it: a state written
// before the resource had an identity fails its next refresh
resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
```

```go
// ✅ Good — the identity is written wherever the state is
func (r *widgetResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = idIdentitySchema()
}

func (r *widgetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
resp.Diagnostics.Append(resp.Identity.Set(ctx, idIdentity{ID: state.ID})...)
```

Each resource's examples hold `import.sh` and `import-by-identity.tf`, and its acceptance test imports it
both ways (`ImportStateKind: resource.ImportBlockWithResourceIdentity`).

## 3. A 404 in Read Removes the Resource From State

When `Read` gets a 404 from the API, the object was deleted outside Terraform. Remove it from state and
return without an error, so the next plan proposes to create it again. Any other error is an error
diagnostic.

```go
// ❌ Bad — a deleted object fails every plan until someone edits the state by hand
widget, err := r.client.GetWidget(ctx, state.ID.ValueString())
if err != nil {
	resp.Diagnostics.AddError("Unable to read widget", err.Error())
	return
}
```

```go
// ✅ Good — drift is reported as a planned create, not as a failure
widget, err := r.client.GetWidget(ctx, state.ID.ValueString())
if errors.Is(err, client.ErrNotFound) {
	resp.State.RemoveResource(ctx)
	return
}
if err != nil {
	resp.Diagnostics.AddError("Unable to read widget", err.Error())
	return
}
```

## Checklist

- [ ] The resource implements `resource.ResourceWithImportState`
- [ ] The import ID is the identifier the Multica API returns
- [ ] The resource implements `resource.ResourceWithIdentity`, and `ImportState` accepts the ID and the identity
- [ ] Create, Read and Update set the identity next to every `State.Set`
- [ ] A composite import ID joins its parts with `/`
- [ ] The examples hold `import-by-identity.tf`, and the acceptance test imports by identity
- [ ] `Read` calls `resp.State.RemoveResource(ctx)` on a 404 and returns no error diagnostic
- [ ] Every other API error in `Read` is an error diagnostic

## References

- [tf-attrs](tf-attrs.md) - Related: Owns how the attributes `Read` fills in are modelled
- [tf-apply-safety](tf-apply-safety.md) - Related: Owns what Create, Update and Delete may leave on the server
- [principle-readability](principle-readability.md) - Foundation: Why each API call is its own checked step

## External References

- [Terraform Plugin Framework — Resource import](https://developer.hashicorp.com/terraform/plugin/framework/resources/import)
- [Terraform Plugin Framework — Resource identity](https://developer.hashicorp.com/terraform/plugin/framework/resources/identity)
- [Terraform Plugin Framework — Read](https://developer.hashicorp.com/terraform/plugin/framework/resources/read)
