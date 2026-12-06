---
name: "go-globals"
description: "Package-level state: no mutable globals, no init functions, dependencies passed explicitly (the client through Configure), only constants and sentinel errors at package level. Load when declaring a package-level var, writing init, or sharing state between resources"
type: "core"
scope: "global"
---

# Package-Level State

## 1. No Mutable Globals

A package-level `var` holds only values that never change after program start: sentinel errors, compiled
regular expressions, interface-compliance assertions. Anything a resource needs at run time, above all the API
client, reaches it explicitly: the provider builds it in `Configure` and each resource receives it in its own
`Configure`. Terraform may run several provider instances in one process, and a global is shared by all.

```go
// ❌ Bad — the second provider alias silently overwrites the first one's client
var apiClient *client.Client

func (p *MulticaProvider) Configure(...) { apiClient = client.New(cfg) }
```

```go
// ✅ Good — each resource holds the client of the provider that configured it
func (r *widgetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	multicaClient, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *client.Client, got %T.", req.ProviderData))
		return
	}
	r.client = multicaClient
}
```

## 2. No `init` Functions

Do not write `func init()`. It runs at import time, in an order the reader cannot see, and cannot report
an error. Initialize in a constructor, or in a package-level `var` whose value is a constant expression.

## Checklist

- [ ] Package-level vars are only sentinels, compiled constants and interface assertions
- [ ] Run-time dependencies are passed through `Configure` or a constructor
- [ ] No `func init()` (`gochecknoinits`)

## References

- [go-interfaces](go-interfaces.md) - Related: Owns the interface assertions allowed at package level

## External References

- [Uber Go Style Guide — Avoid Mutable Globals, Avoid init()](https://github.com/uber-go/guide/blob/master/style.md)
