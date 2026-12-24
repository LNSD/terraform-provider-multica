---
name: "tf-attrs"
description: "Modelling Multica endpoints that replace a whole collection (skill bindings, env maps) as full-state attributes, never merged, what leaving a collection or a scalar attribute unset means, one owner per relationship, JSON documents the provider only partly models (workspace settings), data sources reading a missing value as null, and the one wording a description uses per case. Load when adding or describing an optional attribute, a collection attribute, a resource for a relationship, or an attribute backed by part of a JSON document"
type: "core"
scope: "global"
---

# Full-State Attributes for Replace Endpoints

**MANDATORY for ALL attributes backed by a Multica endpoint that replaces a whole collection; §3 and §5 apply to every list, set or map attribute of a resource, §4 to every optional scalar the UI can change; §6 to every attribute backed by part of a JSON document; §7 to every data source attribute; §8 to every attribute description**

## 1. The Attribute Is the Whole Collection

Some Multica endpoints replace everything they hold in one call: an agent's skill bindings, an env map.
Model each as one attribute holding the whole collection. When Terraform owns the write, send exactly what the
plan holds; on read, store exactly what the API returns. Never merge the plan with what the server already has.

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
drift in the next plan instead of being silently kept. A JSON document the provider only partly models is the
one exception ([§6](#6-a-partly-modelled-json-document-manages-only-its-configured-keys)).

## 3. Unset Means Empty or Unmanaged, and the Description Says Which

A collection attribute left out of the configuration means one of two things, and its description says
which in a sentence starting "Left unset":

- **Empty**: `Optional`, `Computed`, with an empty `Default`. Leaving it out removes every entry, including
  ones added in the UI. Use it only where nothing outside Terraform is expected to add entries. Every
  collection the UI can change is unmanaged, so this meaning is kept for a future attribute where nothing
  outside Terraform adds entries.
- **Unmanaged**: `Optional`, `Computed`, no `Default`, `UseStateForUnknown`. Leaving it out keeps what the
  server holds and writes nothing; an explicit empty value (`[]`, `{}`) removes every entry. For a collection
  written on its own, Create and Update decide from the configuration, not the plan: a null config value means
  no write and no request field,
  because `UseStateForUnknown` fills the plan with the server's value. The agent's `permission_mode` write
  follows the same guard.
  A collection whose read is audited or needs more permission than the resource is also read only while it
  is managed: never set, it stays null in state and is not fetched, as with an agent's `custom_env`.
  A JSON document attribute, such as an agent's `mcp_config`, follows the same rule; its explicit empty
  value is `jsonencode(null)`. A non-secret JSON document uses `jsontypes.Normalized`; a secret one keeps
  the base type (rule tf-attrs-sensitive, §3).

A collection the schema requires or forbids depending on another attribute, such as a property's `options`
by property type, has no unset case to choose; it states that condition in its description instead. So does
one written together with other attributes, such as an agent's `invocation_targets` with `permission_mode`:
its "Left unset" sentence names what each of those settings does to it.

```go
// ❌ Bad — the description does not say that leaving it out unbinds the skills the UI added
"skill_ids": schema.SetAttribute{
	Description: "UUIDs of the workspace skills bound to the agent.",
	Optional:    true,
	Computed:    true,
	Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
},
```

```go
// ✅ Good — unset leaves the bindings alone, and the description says so
"skill_ids": schema.SetAttribute{
	Description: "UUIDs of the workspace skills bound to the agent, as a whole set. " +
		"Left unset, the bindings on the server are not managed; `[]` unbinds every skill.",
	Optional:      true,
	Computed:      true,
	PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
},
```

## 4. A Scalar the UI Can Change Is Unmanaged When Unset

An optional scalar that people can also change in Multica (a status, a model, a description, a folder, an
`enabled` flag) is unmanaged when unset, as a collection is: `Optional`, `Computed`, no `Default`,
`UseStateForUnknown`. Create and Update send it only when the configuration sets it, reading `config`, not
`plan`. Against an endpoint that writes the whole object, the request field is an `omitempty` pointer, or
the server's value is sent back for it. Create leaves it to the server's default. Its description says so in
the "Left unset" sentence of [§8](#8-one-wording-per-case), and names the value that clears it. An unmanaged value shows no drift; that is the point.

Clearing on purpose takes an explicit value, since HCL cannot tell `null` from unset:

- **Text**: `""` clears it.
- **A value the API clears with `null`** (a lead, a date, a parent folder): `""` too. The provider sends
  `null`, and Read stores a missing value as `""`, so a configuration holding `""` plans no change.

A `Default` stays only where the default is the one safe value and nothing outside Terraform changes it; the
description says why. A scalar the server rewrites as a side effect of another write
keeps `UseStateForUnknown`; in `ModifyPlan`, when it is unset in the configuration and the attribute that
triggers the rewrite changes, mark it unknown, as with an agent's `model` when `runtime_id` changes.
Otherwise the apply fails with "Provider produced inconsistent result". Removing a `Default` this way is not
breaking ([tf-breaking-changes](tf-breaking-changes.md) §1): existing state plans no change.

```go
// ❌ Bad — a project moved on in the UI is planned back to planned, and the next apply writes it
"status": schema.StringAttribute{
	Optional: true,
	Computed: true,
	Default:  stringdefault.StaticString("planned"),
},
```

```go
// ✅ Good — unset keeps what Multica holds, and the description says so
"status": schema.StringAttribute{
	Description: "Where the project stands: `planned`, `in_progress`, `paused`, `completed` or `cancelled`." +
		" Left unset, Terraform does not manage it, so a change made in Multica is kept; a new project is `planned`.",
	Optional:      true,
	Computed:      true,
	PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
},
```

## 5. One Relationship, One Owner

[tf-apply-safety §1](tf-apply-safety.md#1-one-resource-one-api-object) picks the owner by the API's write
granularity: a collection replaced in one call is an attribute, entries added and removed one call at a time
are a resource. Once picked, a relationship such as an agent's skills or a squad's members is managed by that
owner, never by both. The one exception is an inline attribute that is
unmanaged when unset ([§3](#3-unset-means-empty-or-unmanaged-and-the-description-says-which)): a
configuration that uses the separate resource leaves it out, so the two never write the same entries. This
is how an existing inline attribute stays while a separate resource is added for the same relationship.
Otherwise each apply of one undoes the other.

The two owners have names, as in other providers (Google IAM `_policy` and `_member`, GitHub
`team_members` and `team_membership`). The inline attribute is **authoritative**: set, it is the whole
collection and removes entries added elsewhere. This naming is for a relationship (an agent's skills, a
squad's or project's members) and for entries the UI adds one at a time (a property's options), not for a
list of plain values such as `custom_args`. A resource for one entry is **non-authoritative**: it
manages only its own entry and leaves the others alone. The description says which: an authoritative
attribute's starts "Authoritative.", a non-authoritative resource's starts "Non-authoritative.". When both
exist for one relationship, each description names the other in a sentence starting "Do not combine".

```go
// ✅ Good — the reader learns the kind, and which resource not to mix it with
"members": schema.SetNestedAttribute{
	Description: "Authoritative. Every member of the squad except the leader, as a whole set. " +
		"Do not combine with `multica_squad_member` on the same squad. " +
		"Left unset, the members on the server are not managed; `[]` removes every member except the leader.",
```

## 6. A Partly Modelled JSON Document Manages Only Its Configured Keys

A JSON attribute the provider owns whole, such as an agent's `mcp_config` or `runtime_config`, follows §1–§3;
this section is for a document that also holds keys the provider does not model, such as workspace `settings`.
A document the server returns masked cannot be merged, since the merge would send the mask back as the
value, so it is owned whole.
Sending only the configured keys erases keys set in the UI, and storing the whole document makes every UI key
drift. So:

- **Known keys are typed attributes.** Each key the provider models is its own attribute (or nested
  attribute), following §3: left unset, the key is unmanaged and not written. Keys the provider does not model
  are never read into state.
- **Every write merges into the document just read.** Create and Update read the document from the server,
  set the managed keys on it, typed or raw, and send the merged document.
- **A raw JSON attribute only when unavoidable**, for keys too open to type. Its `Read` keeps only the
  top-level keys present in prior state. Its description says "Only the keys set here are managed; other keys
  are kept."
- Removing a key from the configuration stops managing it; it is not deleted from the server.

The merge here does not break §1: §1 is for a collection the configuration owns whole, this is for a
document it owns in part.

```go
// ❌ Bad — sends only the managed keys, so every key set in the UI is erased
err := r.client.UpdateWorkspaceSettings(ctx, id, configured)
```

```go
// ✅ Good — the managed keys, from typed attributes or a raw JSON attribute,
// are merged into what the server holds now; configured comes from the
// configuration, not the plan (§3)
current, err := r.client.GetWorkspaceSettings(ctx, id)
if err != nil {
	resp.Diagnostics.AddError("Reading workspace settings", err.Error())
	return
}
maps.Copy(current, configured)
err = r.client.UpdateWorkspaceSettings(ctx, id, current)
```

## 7. A Data Source Reads a Missing Value as Null

A data source attribute that Multica does not hold a value for, nil or `""` in the response, reads as
null, never `""`. Null is what `coalesce`, `try` and `!= null` expect. Every data source model reads a string
through `stringOrNull` or `stringPointerOrNull`, and
`TestDataSources_Source_ReadStringsOnlyThroughStringOrNull` fails on any other read. Its description says
when it is null. A polymorphic ID, such as an assignee or a lead, comes with the attribute naming its type
(`assignee_type`, `lead_type`), since the ID alone cannot be used safely. Resources keep their stored shape
(§4): a cleared value there is `""`, so a configuration holding `""` plans no change.

```go
// ❌ Bad — a project without a lead reads lead_id = "", which coalesce and != null treat as set
LeadID: types.StringValue(stringOrEmpty(item.LeadID)),
```

```go
// ✅ Good — no lead reads as null
LeadID: stringPointerOrNull(item.LeadID),
```

## 8. One Wording per Case

The same fact reads the same in every resource and data source. A description uses these sentences word for word:

| Case | Wording |
|---|---|
| A scalar that is unmanaged when unset (§4) | "Left unset, Terraform does not manage it, so a change made in Multica is kept" |
| A collection or a whole JSON document that is unmanaged when unset (§3) | "Left unset, the \<entries\> on the server are not managed" |
| What a new object gets, and the value that clears the attribute, in this order | "; a new project is `planned`; `""` clears it" after either sentence, each part only when it applies |
| What Multica holds until someone changes it, on a resource that adopts an existing object and so creates none | ". Defaults to `true` in Multica." after the "Left unset" sentence |
| A fixed set of values | what the attribute means, a colon, then each value in backticks, the last after "or": "What `lead_id` names: `member` or `agent`." A value may carry a note in parentheses. Never "One of" |
| A change that replaces the object | "Changing it replaces the \<object\>", on each such attribute, not only in the resource's description |

An attribute whose unset case is neither, such as an agent's `permission_mode`, which is written together with
other attributes, has its own sentence starting "Left unset, ".

```go
// ❌ Bad — a third way to say the same thing, so the reader looks for a difference
Description: "One of `public`, `private`. Unset leaves what Multica holds.",
```

```go
// ✅ Good — the wording every other scalar uses
Description: "Who sees the action: `public` (every member) or `private` (the user of the provider's token). " +
	"Left unset, Terraform does not manage it, so a change made in Multica is kept; a new action is `public`.",
```

`TestResourceSchemas_UnmanagedAttributes_SayLeftUnset` holds the first two rows.

## Checklist

- [ ] An endpoint that replaces a whole collection is one attribute holding the whole collection
- [ ] Create and Update send exactly the planned collection when Terraform owns the write (an unmanaged one only when set in the configuration); nothing is merged with server state
- [ ] Read stores the collection the API returns, unfiltered
- [ ] Each collection attribute is empty or unmanaged when unset, and its description says which
- [ ] An optional scalar the UI can change is unmanaged when unset, sent only when set in the configuration, with a "Left unset" sentence naming the value that clears it; a `Default` stays only where the description says why
- [ ] `TestResourceSchemas_OptionalAttributes_AreUnmanagedWhenUnset` passes: every optional attribute is `Computed` with no `Default`, or sits on its allowlist with a reason
- [ ] Descriptions use the wording of §8
- [ ] A relationship has one owner: an inline attribute or a separate resource, both only when the inline attribute is unmanaged when unset
- [ ] A collection attribute for a relationship, or for entries the UI adds one at a time, has a description that starts "Authoritative.", a one-entry resource's "Non-authoritative."; when both exist, each names the other in a "Do not combine" sentence
- [ ] A partly modelled JSON document: known keys are typed attributes; every write merges the managed keys into the document just read; a raw JSON attribute reads only the keys in prior state

## References

- [tf-resources](tf-resources.md) - Related: Owns the Read lifecycle this attribute is refreshed in
- [tf-apply-safety](tf-apply-safety.md) - Related: Owns rule 7, a resource owns only what it declares
- [principle-readability](principle-readability.md) - Foundation: One request per update keeps the handler plain
