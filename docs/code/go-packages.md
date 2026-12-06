---
name: "go-packages"
description: "Package layout: everything under internal/, short lowercase package names, one responsibility per package, dependencies flow provider to resources to client, one file per resource. Load when adding a package or file, moving code between packages, or importing a sibling"
type: "core"
scope: "global"
---

# Package Layout

## 1. Code Lives Under `internal/`

All packages except `main` live under `internal/`, so nothing outside this module can import them and
every API can change freely. A package is named by one short lowercase word that matches its directory:
`client`, `provider`, `resources`. No `util`, `common` or `helpers`: a name that says nothing attracts
everything.

## 2. Dependencies Flow One Way

`main` imports `provider`; `provider` imports `resources` and `datasources`; those import `client`.
`client` imports none of them and knows nothing about Terraform. A package never imports one above it;
when two packages need the same thing, it moves down, not sideways.

```go
// ❌ Bad — the API client now depends on the Terraform framework, and a schema
// change can break the HTTP layer
package client

import "github.com/hashicorp/terraform-plugin-framework/types"
```

```go
// ✅ Good — the client speaks plain Go types; resources convert at their edge
package client

type Agent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
```

## 3. One File per Resource or Data Source

Each resource lives in `internal/resources/<name>.go` and each data source in
`internal/datasources/<name>.go`, holding its type, model, schema and CRUD methods. Its tests sit beside it, in the
files [tests-organization](tests-organization.md) names for each kind of test.

## Checklist

- [ ] New packages live under `internal/` with a short, meaningful lowercase name
- [ ] No package imports one above it in the provider → resources → client chain
- [ ] `internal/client` imports nothing from the Terraform framework
- [ ] One file per resource or data source, tests beside it as tests-organization names them

## References

- [go-imports](go-imports.md) - Related: Owns how the imports themselves are written
- [tests-organization](tests-organization.md) - Related: Owns where each kind of test lives
- [principle-readability](principle-readability.md) - Foundation: A layout a newcomer can predict
