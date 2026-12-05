---
name: "go-interfaces"
description: "Interfaces: declared by the consumer, small, accept interfaces and return concrete types, compile-time compliance assertions for framework interfaces. Load when declaring an interface, accepting one, or implementing a framework interface"
type: "core"
scope: "global"
---

# Interfaces

## 1. The Consumer Declares the Interface

An interface lives in the package that uses it, holds only the methods that package calls, and is declared
when a second implementation (often a test double) exists, not before. A producer returns its concrete type.

```go
// ❌ Bad — the client package exports an interface mirroring its whole API,
// so every new method changes two declarations and every fake
type ClientInterface interface { GetAgent(...); ListAgents(...); /* 30 more */ }
```

```go
// ✅ Good — client returns *Client; a consumer that needs a fake declares what it calls
type agentGetter interface {
	GetAgent(ctx context.Context, id string) (*client.Agent, error)
}
```

## 2. Assert Framework Interfaces at Compile Time

Every resource and data source asserts the framework interfaces it implements with a blank package-level
declaration, so a missing method is a build error rather than a silently skipped feature.

```go
// ✅ Good — forgetting ImportState no longer compiles
var (
	_ resource.Resource                = &widgetResource{}
	_ resource.ResourceWithConfigure   = &widgetResource{}
	_ resource.ResourceWithImportState = &widgetResource{}
)
```

## Checklist

- [ ] Interfaces are declared by their consumer and hold only what it calls
- [ ] Constructors and functions return concrete types
- [ ] Each resource and data source asserts every framework interface it implements

## References

- [go-globals](go-globals.md) - Related: Owns what else may sit at package level

## External References

- [Go Wiki — Go Code Review Comments: Interfaces](https://go.dev/wiki/CodeReviewComments#interfaces)
- [Uber Go Style Guide — Verify Interface Compliance](https://github.com/uber-go/guide/blob/master/style.md)
