---
name: "tests-functions"
description: "Inside a Go test function: Test<Unit>_<Condition>_<Expectation> names, mandatory //* Given, //* When, //* Then markers, one behaviour per test, one test function per case (no table-driven loops), got/want messages, and the sleep and order-dependence bans. Load when writing or reviewing a Go test, or naming one"
type: "core"
scope: "global"
---

# Test Function Naming and Structure

A test's name is read far more often than its body, usually as one red line in CI output by someone who has
not opened the file. The name says what broke, the message says how, and the test's narrowness says where.

## 1. `Test<Unit>_<Condition>_<Expectation>` Names

Each test is named `Test<Unit>_<Condition>_<Expectation>`: what is exercised, under what circumstance, and
what should happen. Each segment is `MixedCaps`. The expectation is the segment most often missing, and it is
what makes the CI line legible: `TestReadAgent_With404` says something about 404s broke, not what.

The condition is left out only when the unit takes no input that varies between cases. The word "Test" never
appears again after the prefix. Use `FailsPlan` when the expected outcome is a failed plan.

```go
// ❌ Bad — the CI line names a topic, not a broken promise
func TestValueOrEnv(t *testing.T)
func TestReadAgentNotFound(t *testing.T)
```

```go
// ✅ Good — each name is a sentence about a promise
func TestValueOrEnv_WithNullValue_ReturnsEnvironmentVariable(t *testing.T)
func TestReadAgent_WhenServerAnswers404_RemovesResourceFromState(t *testing.T)
```

## 2. Given, When, Then Markers

Every test body is three parts in order, marked by the comments `//* Given`, `//* When` and `//* Then`, each
alone on its line. Prose goes on the next line as an ordinary comment. Keyword-only markers are found by one
pattern, which `gofmt` leaves alone: `^\s*//\* (Given|When|Then)$`. The `*` sets a marker apart from prose
comments, so `grep -rnE '^\s*//\* (Given|When|Then)$' --include='*_test.go' .` lists every test phase.

| Marker | Holds |
|---|---|
| `//* Given` | Preconditions: inputs, servers, environment, and the values the case turns on, bound to named locals |
| `//* When` | **Exactly one** call to the unit under test, its arguments names and literals |
| `//* Then` | Every assertion on what that call returned or changed |

All three appear in every test. A test that builds nothing still binds the value its case turns on under
`//* Given`, so `//* When` holds the call alone.

```go
// ✅ Good — one call under When, and Then only checks
func TestValueOrEnv_WithNullValue_ReturnsEnvironmentVariable(t *testing.T) {
	//* Given
	t.Setenv("MULTICA_WORKSPACE", "from-env")
	configured := types.StringNull()

	//* When
	got := valueOrEnv(configured, "MULTICA_WORKSPACE")

	//* Then
	if got != "from-env" {
		t.Errorf("valueOrEnv(null) = %q, want %q", got, "from-env")
	}
}
```

The test reads top to bottom. Each marker appears once, at the indent of the function body, in the order
Given, When, Then; never inside a call, a literal, a loop or a function literal. `just lint` fails on a
marker indented deeper than the body.

What the call under `//* When` receives is built under `//* Given` and passed by name. A `resource.Test`
step holds its configuration, `PreConfig`, import fields, recorders and captures a later step reads, and no
assertion: no `Check`, `ExpectError` or asserting state or plan check. The `internal/multicatest` recorders
keep what the framework saw: a `State` or `Plan` per asserted step, named for it (`created`, `updated`), a
`Query`, and `Errors` as the `ErrorCheck` in place of `ExpectError`. `//* Then` holds every assertion, at
least one statement: the recordings in step order, the expected errors in order, and the destroy, which
`resource.Test` runs before it returns. The framework's empty plan after each apply and `ImportStateVerify`
stay in the step.

```go
// ❌ Bad — the assertions sit in the steps, and Then has nothing to do
//* Given
steps := []resource.TestStep{{
	Config:      config,
	ExpectError: regexp.MustCompile("No member found"),
}}

//* When
resource.Test(t, resource.TestCase{
	ProtoV6ProviderFactories: providerFactories(),
	Steps:                    steps,
})

//* Then
// resource.Test has failed t unless the plan failed with that error.
```

```go
// ✅ Good — Given records, Then asserts
//* Given
var failed multicatest.Errors
steps := []resource.TestStep{{Config: config}}

//* When
resource.Test(t, resource.TestCase{
	ProtoV6ProviderFactories: providerFactories(),
	ErrorCheck:               failed.Record,
	Steps:                    steps,
})

//* Then
failed.Match(t, regexp.MustCompile("No member found"))
```

`just lint` rejects misplaced markers, marker lines inside strings, a `//* When` with anything other than
one statement, and an empty `//* Then`.

## 3. One Behaviour Per Test

A test exercises one behaviour. Several checks of that one outcome are fine; a second call the test also
cares about is a second test, because a failure in the first hides whether the second works.

## 4. One Test Function Per Case

Each case is its own test function, named for its condition. Do not write a table of cases looped over with
`t.Run`. A table moves the case's meaning into a row far from the body, the function name cannot carry a
condition shared by every row, and one failure message has to fit them all. The repetition of a test per
case is the point; setup too heavy to repeat goes into a helper that calls `t.Helper()`, never into a table.

```go
// ❌ Bad — the name cannot say which case failed, and the case lives in a row
func TestValueOrEnv(t *testing.T) {
	for _, tc := range []struct{ name, env, want string }{{"null", "e", "e"}, {"set", "", "s"}} {
		t.Run(tc.name, func(t *testing.T) { /* ... */ })
	}
}
```

## 5. Messages State Got and Want

A failure reads `<call> = <got>, want <want>`, so it explains itself without the source. Use `t.Fatalf` only
when the rest of the test cannot run; otherwise `t.Errorf`, so every check reports.

## 6. Forbidden: Sleeping, Real Network, Order Dependence

No `time.Sleep` to wait for anything. Which tests may reach a server, and when they run, is
[tests-organization](tests-organization.md). No test depends on another having run first; each sets its own environment with
`t.Setenv` and its own files with `t.TempDir`.

## Checklist

Before committing a test, verify:

- [ ] Every test is named `Test<Unit>_<Condition>_<Expectation>`; only a unit with no varying input omits the condition
- [ ] Every test has `//* Given`, `//* When` and `//* Then`, each alone on its line
- [ ] Each marker appears once, at the function body's indent, in order; none inside the When call
- [ ] Steps are built under `//* Given` and hold recorders and captures, never a check or an expected error
- [ ] `//* Then` holds every assertion, at least one statement, recorders asserted in step order
- [ ] `//* When` holds exactly one call to the unit under test, its arguments names or literals
- [ ] No test exercises a second behaviour it also checks
- [ ] No table of cases and no `t.Run` loop; each case is its own named test function
- [ ] Failure messages state got and want; helpers call `t.Helper()` (`thelper`)
- [ ] No `time.Sleep`, no server beyond what tests-organization allows for the test's kind, no dependence on test order

## References

- [tests-organization](tests-organization.md) - Related: Which tests may reach a server, and when they run
- [principle-readability](principle-readability.md) - Foundation: A test is read top to bottom like any code

## External References

- [Go Wiki — Go Code Review Comments: Useful Test Failures](https://go.dev/wiki/CodeReviewComments#useful-test-failures)
- [Martin Fowler — Given When Then](https://martinfowler.com/bliki/GivenWhenThen.html)
