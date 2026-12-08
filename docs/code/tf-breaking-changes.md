---
name: "tf-breaking-changes"
description: "What counts as a breaking change to the provider, which release may carry one, deprecating an attribute before removing it, and migrating state when its stored shape changes. Load when removing, renaming or retyping a resource or attribute, changing a default, required or computed flag, or changing what an attribute stores"
type: "core"
scope: "pkg:golang/github.com/hashicorp/terraform-plugin-framework"
---

# Breaking Changes and Deprecation

**MANDATORY for ALL changes to a resource, data source or provider schema, and to what a resource stores in state**

## 1. What Is Breaking

A change is breaking when a configuration and state that worked with the previous release fail, or plan a
change, after the upgrade with nothing edited. That covers:

- Removing or renaming a resource, data source, attribute or block.
- Changing an attribute's type, or a block's nesting.
- Making an attribute required, adding a required attribute or block to an existing schema, or making an
  optional attribute computed-only.
- Adding, changing or removing a `Default`, or dropping `Computed` from an optional attribute: the plan no
  longer matches the state and the diff never converges.
- Narrowing a validator, so a value accepted before is refused.
- Changing what an attribute stores without migrating the state (§4).

Removing a `Default` while the attribute stays `Computed` and keeps its state value
(`UseStateForUnknown`) is not breaking: the stored value plans no change, and only an attribute left
unset stops being reset.

`just schema-breaking-check` compares the schema with the last release; the `schema` workflow compares
every pull request with its base branch. A schema does not record defaults or validators, so the reviewer checks those.

## 2. Breaking Changes Wait for a Breaking Release

A patch release (`0.1.x`) adds and fixes, never breaks. While the provider is below 1.0, a breaking change
ships in the next minor release (`0.1` to `0.2`); from 1.0 on, in the next major release. A pull request
that breaks on purpose carries the `breaking-change` label, which lets the `schema` workflow pass, and is
merged only once the release it waits for is the next one.

## 3. Deprecate One Release Before Removing

An attribute or resource is removed only after a release has shipped it with `DeprecationMessage`, naming
what replaces it. Terraform then warns every user who still sets it.

Removing an attribute without that warning makes every configuration that sets it fail to plan.

```go
// ✅ Good — one release warns, the next breaking release removes it
"avatar": schema.StringAttribute{
	Optional:           true,
	DeprecationMessage: "Use avatar_url instead. avatar is removed in 0.3.0.",
},
```

## 4. A Change to the Stored Shape Bumps the Schema Version

When what a resource stores changes (an attribute renamed, a value encoded differently), raise the schema
`Version` and implement `ResourceWithUpgradeState` with an upgrader from every earlier version, so the state
of an existing resource is rewritten instead of planned as a change.

```go
// ✅ Good — state written by version 0 is read with its old schema and rewritten
func (r *agentResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: {PriorSchema: agentSchemaV0(), StateUpgrader: upgradeAgentStateV0},
	}
}
```

## 5. A Breaking Commit Is Marked

The commit of a breaking change carries `!` before its colon (`feat(resources)!:`), so the release's
`CHANGELOG.md` section lists it under `BREAKING CHANGES`, with the upgrade step in the commit summary.

## Checklist

- [ ] No resource, data source, attribute or block is removed, renamed or retyped outside a breaking release
- [ ] No `Default` is added, changed or removed, and no `Computed` dropped, outside a breaking release, unless the attribute stays `Computed` with its state value kept
- [ ] No existing schema gains a required attribute or block, and no validator narrows, outside a breaking release
- [ ] A removed attribute or resource shipped with `DeprecationMessage` in an earlier release
- [ ] A change to what a resource stores raises its schema `Version` and adds a `StateUpgrader`
- [ ] A breaking pull request carries the `breaking-change` label and its commit a `!`

## References

- [tf-attrs](tf-attrs.md) - Extends: Owns how an attribute is modelled, including when it is computed
- [tf-resources](tf-resources.md) - Related: Owns the resource lifecycle a state upgrade plugs into
- [tf-apply-safety](tf-apply-safety.md) - Related: Owns what an apply may change in Multica

## External References

- [AWS provider — Breaking changes](https://github.com/hashicorp/terraform-provider-aws/blob/main/docs/breaking-changes.md)
- [Terraform Plugin Framework — Deprecations](https://developer.hashicorp.com/terraform/plugin/framework/deprecations)
- [Terraform Plugin Framework — State upgrade](https://developer.hashicorp.com/terraform/plugin/framework/resources/state-upgrade)
