---
name: "tests-organization"
description: "Which kinds of Go test exist and where each lives: unit tests, provider tests against a fake server, acceptance tests under TF_ACC, upstream contract tests and the e2e suite, with their file names, packages and when they run, plus how test helpers are written. Load when adding a test file, choosing which kind of test to write, or writing a test helper"
type: "core"
scope: "global"
---

# Test Organization

A test's kind decides what it may touch and when it runs. The file name says the kind, so a reader knows
before opening a file whether it needs a server, and `go test ./...` on a laptop never needs one.

## 1. Five Kinds of Test

| Kind | File | Package | Runs |
|---|---|---|---|
| Unit | `<name>_test.go`, or `<name>_<facet>_test.go` beside a sibling | the package itself | always; no network, an HTTP client is tested against the fake server of `internal/multicatest` |
| Provider against a fake server | `<name>_<facet>_test.go`, `resource.UnitTest` | `<package>_test` | always |
| Acceptance | `<name>_e2e_test.go`, `TestAcc<Object>_...`, `resource.Test` | `<package>_test` | only under `TF_ACC=1`, against a Multica server |
| Upstream contract | `upstream_<facet>_test.go` in `internal/client` | the package itself | the contract test only when `MULTICA_UPSTREAM_DIR` names a checked-out release; CI runs it |
| E2E suite | `e2e/<name>_test.go`, build tag `e2e` | `e2e` | only with `-tags e2e`, against a server Testcontainers starts |

`<name>` is the file under test: the tests of `widget.go` live in `widget_test.go`, `widget_e2e_test.go` or
`widget_<facet>_test.go`, never in a file named for something else. A facet names the behaviour the file
covers, such as `widget_retry_test.go`, when one file would hold too much.

A test that reaches into unexported code is a unit test in the package itself. A test that drives the
provider through Terraform imports it from `<package>_test`, as a user's configuration would.

"e2e" has two meanings here: a `*_e2e_test.go` file beside the code holds acceptance tests, while "the e2e
suite" is only the `e2e/` directory. `just test-acceptance` runs the first, `just test-e2e` the second.

How an acceptance test is written is in [tests-acc](tests-acc.md). The e2e suite checks the server through
the upstream `multica` CLI, never through the provider's state or its own client, so the two disagree only
when the provider is wrong. That is why its tests assert with `Check` functions that read the server, while
the state checks of [tests-acc](tests-acc.md) §3 apply to acceptance tests, which assert the provider's state.

```go
// ✅ Good — widget_e2e_test.go: the name says it needs a server, the package says it uses only the public API
package resources_test

func TestAccWidget_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	// ...
	resource.Test(t, resource.TestCase{ /* ... */ })
}
```

```go
// ❌ Bad — widget_test.go: a plain `go test ./...` reads like a unit test, then fails without a server
package resources

func TestWidget_Create(t *testing.T) {
	resource.Test(t, resource.TestCase{ /* ... */ })
}
```

## 2. Helpers

A helper that receives `t *testing.T` calls `t.Helper()` first, so a failure points at the test's line, and
removes what it creates with `t.Cleanup`, so the test body holds no teardown. A function the test framework
calls back, such as a `CheckDestroy` or a `knownvalue.Check`, keeps the framework's signature and returns
its error instead.

```go
// ✅ Good — the failure line is the test's, and the server stops however the test ends
func newWidgetServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(serveWidgets))
	t.Cleanup(server.Close)
	return server
}
```

A test that runs without a real Multica server gets its fake one from `internal/multicatest`, never from its
own `httptest.NewServer`. It registers only the routes it serves, with `http.ServeMux` patterns, and every
other route answers 404, so a request sent to the wrong endpoint fails. A fixed answer is built from the
client's own response type, so a misspelt field does not compile; a fake that keeps state registers its own
handlers and keeps the upstream behaviour it copies in its object's test file.

```go
// ✅ Good — the route that fails is named, and the answer is the client's type
server := multicatest.Start(t)
server.AnswerJSON("PUT /api/squads/s1", http.StatusOK, client.Squad{ID: "s1", Name: "new"})
server.AnswerJSON("GET /api/squads/s1/members", http.StatusBadRequest, nil)
```

```go
// ❌ Bad — every route answers the same, and a misspelt key in the JSON is silently dropped
server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte(`{"id":"s1","nmae":"new"}`))
}))
```

A helper about one object lives in that object's test file. A helper the acceptance tests of a package
share lives in `<package>_e2e_test.go`, so the next author finds it without knowing which test needed it
first. A helper two test packages need lives in `internal/multicatest`, never copied. The exception is
`providerFactories`, which each package declares under that name: `multicatest` cannot import the provider,
whose own tests use it.

## Checklist

- [ ] The file name says the kind: `_test.go`, `_<facet>_test.go`, `_e2e_test.go`, `upstream_<facet>_test.go`, or `e2e/`
- [ ] `<name>` is the file under test
- [ ] Tests through Terraform live in `<package>_test`; tests of unexported code in the package itself
- [ ] No test outside `TF_ACC=1`, the upstream contract and the e2e suite needs a server it did not start
- [ ] A fake Multica server comes from `internal/multicatest`, its answers from the client's types
- [ ] Helpers that receive `t` call `t.Helper()` and clean up with `t.Cleanup`; framework callbacks return errors
- [ ] Shared acceptance helpers live in `<package>_e2e_test.go`, those of several packages in `internal/multicatest`

## References

- [tests-functions](tests-functions.md) - Related: How one test function is written
- [tests-acc](tests-acc.md) - Related: What an acceptance test must check
- [go-packages](go-packages.md) - Related: One file per resource, which `<name>` follows

## External References

- [Go — Package testing](https://pkg.go.dev/testing)
- [HashiCorp — Acceptance tests](https://developer.hashicorp.com/terraform/plugin/testing/acceptance-tests)
