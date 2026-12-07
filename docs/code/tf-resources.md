---
name: "tf-resources"
description: "Resource import with ImportState and drift handling when Read gets a 404. Load when adding or changing a resource, or its Read or ImportState"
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

func (r *widgetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
```

## 2. A 404 in Read Removes the Resource From State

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
- [ ] `Read` calls `resp.State.RemoveResource(ctx)` on a 404 and returns no error diagnostic
- [ ] Every other API error in `Read` is an error diagnostic

## References

- [tf-attrs](tf-attrs.md) - Related: Owns how the attributes `Read` fills in are modelled
- [tf-apply-safety](tf-apply-safety.md) - Related: Owns what Create, Update and Delete may leave on the server
- [principle-readability](principle-readability.md) - Foundation: Why each API call is its own checked step

## External References

- [Terraform Plugin Framework — Resource import](https://developer.hashicorp.com/terraform/plugin/framework/resources/import)
- [Terraform Plugin Framework — Read](https://developer.hashicorp.com/terraform/plugin/framework/resources/read)
