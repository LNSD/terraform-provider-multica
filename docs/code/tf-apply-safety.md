---
name: "tf-apply-safety"
description: "Apply safety: one API object per resource, saving state between calls, state from the server, plan-time rejection, no implicit moves of work, owning only what is declared, honest destroy. Load when adding or changing a resource, or its Create, Update, Delete or plan checks"
type: "core"
scope: "global"
---

# Apply Safety

**MANDATORY for ALL resources in the project**

## Rule

An apply never leaves the server in a state nobody declared and state does not record: no orphan object,
no half-applied write state cannot see, no silent loss, no work moved as a side effect, no destroy that
cannot be followed by a create. This follows from how a resource is built, not from care at apply time.

The framework sets the stakes. A Create that returns an error before `resp.State.Set` records nothing, so
the object it made is an orphan. An Update that returns an error without `resp.State.Set` keeps the prior
state, whatever the server now holds.

## 1. One Resource, One API Object

A resource manages one object. Objects that are added and removed one at a time, each through its own
endpoint, such as a squad's members or an autopilot's triggers, are each a resource of their own, so each
apply step is one call that lands or does not. A collection the server replaces whole in one call is one
attribute instead, as [tf-attrs](tf-attrs.md) says.

```go
// ❌ Bad — members ride on the squad; one failed add leaves the list half-applied
type squadModel struct {
	ID      types.String `tfsdk:"id"`
	Members types.Set    `tfsdk:"members"`
}
```

```go
// ✅ Good — multica_squad_member is one non-leader membership; the leader comes with the squad
type squadMemberModel struct {
	SquadID    types.String `tfsdk:"squad_id"`
	MemberType types.String `tfsdk:"member_type"`
	MemberID   types.String `tfsdk:"member_id"`
}
```

## 2. Create Saves State Once the Object Exists

When Create needs more than one call, save the created object to state right after the create call,
before any second call, built from the server's answer as rule 4 says. A later failure then leaves a
tainted resource that state describes, not an orphan.

```go
// ❌ Bad — the second call fails and the squad exists with no state
squad, err := r.client.CreateSquad(ctx, create)
// ...
if err := r.client.UpdateSquad(ctx, squad.ID, instructions); err != nil {
	resp.Diagnostics.AddError("Unable to set squad instructions", err.Error())
	return
}
```

```go
// ✅ Good — the squad is recorded before the call that can still fail
squad, err := r.client.CreateSquad(ctx, create)
// ...
resp.Diagnostics.Append(resp.State.Set(ctx, squadToModel(squad))...)
updated, err := r.client.UpdateSquad(ctx, squad.ID, instructions)
if err != nil {
	resp.Diagnostics.AddError("Unable to set squad instructions", err.Error())
	return
}
resp.Diagnostics.Append(resp.State.Set(ctx, squadToModel(updated))...)
```

## 3. Update Saves What Was Written

When Update needs more than one call and a later one fails, save the attributes already written before
returning the error, so the next plan shows only what is still missing.

```go
// ❌ Bad — the agent update landed, but state keeps the old values
agent, err := r.client.UpdateAgent(ctx, id, update)
// ...
if err := r.client.SetAgentEnv(ctx, id, env); err != nil {
	resp.Diagnostics.AddError("Unable to set agent env", err.Error())
	return
}
```

```go
// ✅ Good — the agent update landed; state says so before the env call fails
agent, err := r.client.UpdateAgent(ctx, id, update)
// ...
written := agentToModel(agent, state.Env)
if err := r.client.SetAgentEnv(ctx, id, env); err != nil {
	resp.Diagnostics.Append(resp.State.Set(ctx, written)...)
	resp.Diagnostics.AddError("Unable to set agent env", err.Error())
	return
}
```

## 4. State Comes From the Server's Answer

Fill state from the object the server returns, never from the plan, except for values the server does
not return, such as a write-only MCP server `config`. A write the server ignored then shows as an
inconsistent result instead of passing silently.

```go
// ❌ Bad — a field the server dropped is recorded as applied
resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
```

```go
// ✅ Good — state is what the server holds; the write-only value comes from the plan
model := mcpServerToModel(server)
model.Config = plan.Config
resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
```

## 5. What the Server Would Reject Fails the Plan

Reject in schema validators, `ValidateConfig` or `ModifyPlan` whatever the server would refuse (a rule on one
attribute is a schema validator, a rule across attributes goes in `ValidateConfig`): enums,
formats, attributes that cannot change (`RequiresReplace`), fields an older supported server ignores, and
the server's dry runs where they exist. A workflow `dry_run` answers 200 with the status mappings the
edit needs, so compare those with the configuration rather than trusting the status code.

```go
// ❌ Bad — an unknown category passes the plan and fails half-way through the apply
"category": schema.StringAttribute{Required: true},
```

```go
// ✅ Good — an unknown category fails the plan, not the apply
"category": schema.StringAttribute{
	Required:   true,
	Validators: []validator.String{stringvalidator.OneOf(categories...)},
	PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
},
```

## 6. Work Moves Only When the Configuration Says So

The provider never adds a request that reassigns, remaps or cancels issues, tasks or runs. It sends a
`status_mapping`, a force flag or anything like it only when the configuration wrote it, and shows a
409 "in use" as it is, never retried with force. What the server itself does as part of the operation the
configuration asked for, such as an archive cancelling tasks, is disclosed under rule 8 instead.

```go
// ❌ Bad — a status in use is dropped by remapping its issues behind the user's back
update.StatusMapping = map[string]string{removed: "todo"}
```

```go
// ✅ Good — the mapping is the user's, or absent
update.StatusMapping = mappingFromConfig(plan.StatusMapping)
```

## 7. A Resource Owns Only What It Declares

Create on a singleton or whole-set resource refuses to overwrite content already on the server; the
error says to import it. A singleton that always holds content, such as the workspace's name, adopts it
when every configured attribute already matches and refuses when one differs. A write never resets a field the schema does not expose: send only what the
schema models, or the value read back.

```go
// ❌ Bad — the workspace's existing repositories are replaced without a plan showing them
err := r.client.SetRepos(ctx, plan.Repos)
```

```go
// ✅ Good — existing content stops the create
current, err := r.client.ListRepos(ctx)
// ...
if len(current) > 0 {
	resp.Diagnostics.AddError("Repositories already configured",
		"Import them with `terraform import multica_repos.this <workspace_id>` before managing them.")
	return
}
```

## 8. Destroy Is Honest

Where the server archives instead of deleting, `Read` treats an archived object as gone. The resource's
description lists what destroy does on the server, such as cancelling an agent's tasks or moving a squad's
issues to its leader. A destroy that cannot be undone or repeated warns in the plan.

```go
// ❌ Bad — an archived squad stays in state, so the plan never proposes to create it again
if client.IsNotFound(err) {
	resp.State.RemoveResource(ctx)
	return
}
```

```go
// ✅ Good — an archived squad reads as deleted; other errors stay errors
if client.IsNotFound(err) {
	resp.State.RemoveResource(ctx)
	return
}
if err != nil {
	resp.Diagnostics.AddError("Unable to read squad", err.Error())
	return
}
if squad.ArchivedAt != nil {
	resp.State.RemoveResource(ctx)
	return
}
```

## Checklist

- [ ] Objects added and removed one at a time (not a membership the server creates with its parent) are separate resources; a whole-set replace is one attribute
- [ ] A multi-call Create sets state right after the object is created
- [ ] A multi-call Update sets the written attributes before returning an error
- [ ] State is built from the server's response; only values the server never returns come from the plan
- [ ] Every value the server would reject is rejected at plan time
- [ ] The provider adds no mapping or force flag the configuration did not write; a 409 is shown as is
- [ ] A singleton or whole-set Create fails on existing content
- [ ] No write sends a default for a field the schema does not expose
- [ ] `Read` treats archived as gone, and the description lists what destroy does on the server

## References

- [tf-resources](tf-resources.md) - Related: Owns import and the 404 drift handling archived objects join
- [tf-attrs](tf-attrs.md) - Related: Owns how attributes are typed, computed and validated
- [tf-diagnostics](tf-diagnostics.md) - Related: Owns how the errors these rules raise are reported
- [principle-validate-at-edge](principle-validate-at-edge.md) - Foundation: Why rejection happens at plan time

## External References

- [HashiCorp provider design principles](https://developer.hashicorp.com/terraform/plugin/best-practices/hashicorp-provider-design-principles)
- [Terraform Plugin Framework — Create](https://developer.hashicorp.com/terraform/plugin/framework/resources/create)
- [Terraform Plugin Framework — Update](https://developer.hashicorp.com/terraform/plugin/framework/resources/update)
