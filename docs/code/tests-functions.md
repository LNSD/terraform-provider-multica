---
name: "tests-functions"
description: "Unit test functions: Test<Unit>_<Condition> names, table-driven cases run as t.Run subtests, got/want failure messages, t.Helper in helpers, no sleeps or real network. Load when writing or reviewing a Go unit test"
type: "core"
scope: "global"
---

# Test Functions

## 1. Names Say Unit and Condition

A test is named `Test<Unit>_<Condition>`, and each subtest names its case in plain words. The name is
what a CI log shows, so it must say what broke without opening the file.

## 2. Cases Are Subtests

Several inputs for one behaviour are a table of cases, each run with `t.Run(tc.name, ...)`, so one failing
case neither hides the others nor loses its name.

```go
// ✅ Good — every case reports on its own, by name
func TestValueOrEnv_FallsBackWhenNull(t *testing.T) {
	cases := []struct {
		name  string
		value types.String
		want  string
	}{
		{name: "null value uses env", value: types.StringNull(), want: "from-env"},
		{name: "set value wins", value: types.StringValue("set"), want: "set"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WIDGET_ENV", "from-env")
			if got := valueOrEnv(tc.value, "WIDGET_ENV"); got != tc.want {
				t.Errorf("valueOrEnv() = %q, want %q", got, tc.want)
			}
		})
	}
}
```

## 3. Failure Messages Say Got and Want

A failure reads `<call> = <got>, want <want>`. Helpers that fail a test call `t.Helper()` first, so the
failure points at the caller.

## 4. Forbidden: Sleeps and Real Network

Unit tests never sleep and never reach a real server; an HTTP client is tested against `httptest.Server`.
Tests against a real Multica server are acceptance tests and run only under `TF_ACC=1`.

## Checklist

- [ ] Tests are named `Test<Unit>_<Condition>`
- [ ] Multiple cases run as named `t.Run` subtests
- [ ] Failure messages state got and want; helpers call `t.Helper()`
- [ ] No `time.Sleep` and no real network outside `TF_ACC=1` tests

## References

- [go-errors](go-errors.md) - Related: Owns why tests, unlike provider code, may stop with t.Fatal
