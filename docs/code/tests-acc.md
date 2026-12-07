---
name: "tests-acc"
description: "What an acceptance test of a resource must check: create, update and import steps, CheckDestroy wherever destroy has an outcome the API exposes, state asserted with ConfigStateChecks and statecheck instead of the legacy Check, workspace names unique per run, and which CLI the suite runs under, with query tests skipping on OpenTofu. Load when writing or reviewing a TestAcc test or adding a resource"
type: "core"
scope: "global"
---

# Acceptance Tests

**MANDATORY for ALL acceptance tests in the project**

An acceptance test is the only test that sees the provider and a real Multica server agree. It is worth
what it checks: a test that creates a resource and stops proves the create call returns, not that the
next plan is empty, that an import reads back what was applied, or that destroy removes anything.

## 1. Create, Update and Import Steps

Every resource has an acceptance test whose steps create it, change it in place, and import it with
`ImportStateVerify`. The framework plans again after each step and fails on a non-empty plan, so the create
and update steps prove the read converges with the configuration, and the import step proves an import
reads back the same state. A resource whose every attribute forces replacement replaces it instead of
updating it.

```go
// ✅ Good — create, update in place, then import
steps := []resource.TestStep{
	{Config: widgetConfig(name, "#3b82f6")},
	{Config: widgetConfig(name+"-2", "#ef4444")},
	{ResourceName: "multica_widget.test", ImportState: true, ImportStateVerify: true},
}
```

## 2. CheckDestroy Proves What Destroy Does

A test case sets `CheckDestroy` whenever the API exposes the outcome of destroy: an object it deletes is
looked up and must answer 404, and a workspace setting destroy clears is read back and must be empty. A
resource whose `Delete` archives the object, or a setting the API cannot read back as cleared, has no
outcome to check; its test case says so in a one-line comment, so a missing check is a decision and not an
oversight.

```go
// ✅ Good — destroy is proven, not assumed
resource.Test(t, resource.TestCase{
	ProtoV6ProviderFactories: testProviderFactories,
	CheckDestroy:             checkDestroyed(t, "multica_widget", getWidget),
	Steps:                    steps,
})
```

```go
// 🔶 Acceptable — the API only archives, and the comment says so
resource.Test(t, resource.TestCase{
	// No CheckDestroy: the API archives a widget and never deletes it.
	ProtoV6ProviderFactories: testProviderFactories,
	Steps:                    steps,
})
```

## 3. State Checks, Not `Check`

State is asserted with `ConfigStateChecks` and the `statecheck`, `knownvalue`, `tfjsonpath` and `compare`
packages. HashiCorp calls `Check` and the `TestCheckResourceAttr*` functions legacy: they compare flattened
strings, so `"2"` matches a number and a list size is spelled `"members.#"`. A known value checks the type
too.

A value one step must remember for another is compared with `statecheck.CompareValue`, or captured by a
`knownvalue.Check` when a later `PreConfig` needs it, never by a `Check` that writes a variable.

```go
// ✅ Good — typed values, and the ID compared across steps by the framework
sameID := statecheck.CompareValue(compare.ValuesSame())
ConfigStateChecks: []statecheck.StateCheck{
	statecheck.ExpectKnownValue("multica_widget.test", tfjsonpath.New("size"), knownvalue.Int64Exact(2)),
	sameID.AddStateValue("multica_widget.test", tfjsonpath.New("id")),
},
```

```go
// ❌ Bad — legacy Check: "2" also passes when size is the string "2"
Check: resource.ComposeAggregateTestCheckFunc(
	resource.TestCheckResourceAttr("multica_widget.test", "size", "2"),
),
```

## 4. Names Unique per Run

Every name a test creates in the workspace carries a per-run suffix, such as the process ID, so two runs
against one server, or a run after a failed one left objects behind, never collide on a name.

```go
// ✅ Good — a rerun after a crash does not trip over its own leftovers
name := fmt.Sprintf("tf-acc-widget-%d", os.Getpid())
```

## 5. Both CLIs, and Tests One CLI Lacks Skip

CI runs the whole suite twice, under the OpenTofu the flake pins and under a pinned Terraform, and both
runs must pass. A test that needs a feature only one CLI has skips on the other with `TerraformVersionChecks`,
so the run reports it as skipped instead of failing or leaving it out. Query tests of list resources need
`terraform query`, which Terraform has from 1.14 and OpenTofu lacks; they set `queryVersionChecks`, which
skips below 1.14, the version OpenTofu reports.

```go
// ✅ Good — runs under Terraform, reported as skipped under OpenTofu
resource.Test(t, resource.TestCase{
	TerraformVersionChecks:   queryVersionChecks,
	ProtoV6ProviderFactories: testProviderFactories,
	Steps:                    steps,
})
```

## Checklist

- [ ] Every resource has a test with create, update (or replace) and `ImportStateVerify` import steps
- [ ] Each test case sets `CheckDestroy` for the outcome destroy exposes (gone, or cleared), or a comment says why there is none
- [ ] No `Check` field: state is asserted with `ConfigStateChecks`
- [ ] Values shared between steps go through `statecheck.CompareValue` or a capturing `knownvalue.Check`
- [ ] Every created name carries a per-run suffix
- [ ] A test that needs one CLI skips on the other through `TerraformVersionChecks`

## References

- [tests-organization](tests-organization.md) - Related: Where acceptance tests live and when they run
- [tests-functions](tests-functions.md) - Related: How each test function is named and structured
- [tf-resources](tf-resources.md) - Related: The CRUD behaviour these tests exercise

## External References

- [HashiCorp — TestStep, legacy Check function](https://developer.hashicorp.com/terraform/plugin/testing/acceptance-tests/teststep)
- [HashiCorp — TestCase, CheckDestroy](https://developer.hashicorp.com/terraform/plugin/testing/acceptance-tests/testcase)
- [HashiCorp — Testing patterns](https://developer.hashicorp.com/terraform/plugin/testing/testing-patterns)
