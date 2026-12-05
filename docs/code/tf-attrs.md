---
name: "tf-attrs"
description: "Modelling Multica endpoints that replace a whole collection (skill bindings, env maps) as full-state attributes, never merged. Load when adding an attribute backed by a set or replace endpoint"
type: "core"
scope: "global"
---

# Full-State Attributes for Replace Endpoints

**MANDATORY for ALL attributes backed by a Multica endpoint that replaces a whole collection**

## 1. The Attribute Is the Whole Collection

Some Multica endpoints replace everything they hold in one call: an agent's skill bindings, an env map.
Model each as one attribute holding the whole collection. On create and update, send exactly what the plan
holds; on read, store exactly what the API returns. Never merge the plan with what the server already has.

```go
// ❌ Bad — merging keeps a binding the user removed from the configuration,
// so the plan never converges and the removed skill stays attached
current, _ := r.client.ListSkillBindings(ctx, id)
_ = r.client.SetSkillBindings(ctx, id, union(current, planned))
```

```go
// ✅ Good — the configuration is the whole truth; removing a skill from it detaches the skill
var planned []string
resp.Diagnostics.Append(plan.SkillIDs.ElementsAs(ctx, &planned, false)...)
if resp.Diagnostics.HasError() {
	return
}
err := r.client.SetSkillBindings(ctx, id, planned)
```

## 2. Read Reports What the Server Holds

`Read` stores the collection the API returns, unfiltered, so an entry added outside Terraform shows up as
drift in the next plan instead of being silently kept.

## Checklist

- [ ] An endpoint that replaces a whole collection is one attribute holding the whole collection
- [ ] Create and Update send exactly the planned collection; nothing is merged with server state
- [ ] Read stores the collection the API returns, unfiltered

## References

- [tf-resources](tf-resources.md) - Related: Owns the Read lifecycle this attribute is refreshed in
- [principle-readability](principle-readability.md) - Foundation: One request per update keeps the handler plain
