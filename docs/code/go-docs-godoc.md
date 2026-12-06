---
name: "go-docs-godoc"
description: "Doc comment shapes: endpoint methods end with METHOD /path, errors a caller branches on are named, directive comments last after a blank //, package docs use # headings and [Name] links, wire type fields commented. Load when writing a doc comment on a client method, a wire type, a package, or above a directive"
type: "core"
scope: "global"
---

# Doc Comment Shapes

## 1. An Endpoint Method Ends With Its Request

A method that sends one request documents what it does first, then its `METHOD /path` alone in a
paragraph. A method that composes other calls, or sends none, has no such line.

```go
// ❌ Bad — the route is buried in the sentence, so a reader scanning for the
// endpoint cannot find it, and the caller learns nothing about the result
// Find calls GET /api/widgets/{id}.
func (s *WidgetsService) Find(ctx context.Context, id WidgetID) (*Widget, error)
```

```go
// ✅ Good — what it returns, then the route on its own
// Find returns one widget by UUID. An unknown ID is a 404 (IsNotFound).
//
// GET /api/widgets/{id}
func (s *WidgetsService) Find(ctx context.Context, id WidgetID) (*Widget, error)
```

## 2. An Error the Caller Branches On Is Named

When a caller handles one error apart from the rest, the doc comment says when it happens and how to
match it: `An unknown ID is a 404 (IsNotFound).` A caller writes the branch from the doc, not from the
server's source.

## 3. Directives Come Last

Directive comments (`//go:embed`, `//upstream:`) follow the prose, after a blank `//` line. `go doc`
hides them, and the prose above them stays one block.

```go
// ✅ Good — prose, blank line, directive
// Retire retires a widget. An unknown ID is a 404 (IsNotFound).
//
// POST /api/widgets/{id}/retire
//
//upstream:handler RetireWidget
func (s *WidgetsService) Retire(ctx context.Context, id WidgetID) error
```

## 4. Package Docs Use Headings and Links

A package comment long enough for `doc.go` splits into `# Heading` sections, and names exported
identifiers of its package as `[Name]` doc links, so `go doc` and pkg.go.dev link them.

## 5. Wire Types Document Their Fields

Every field of an exported response type carries a comment saying what the value means, its unit or form, and when
it is empty. A request type's doc comment states what its fields share, such as a nil pointer leaving
the value unchanged; a field comments only where it is an exception or means something the response
field of the same name does not.

## Checklist

- [ ] An endpoint method says what it does, then `METHOD /path` in its own paragraph
- [ ] An error the caller branches on is named in the doc, with how to match it
- [ ] Directive comments come last, after a blank `//` line
- [ ] A long package comment uses `# Heading` and `[Name]` links
- [ ] Every response type field has a comment; request fields only where they differ

## References

- [go-docs](go-docs.md) - Extends: Owns which identifiers carry a doc comment
- [go-packages-files](go-packages-files.md) - Related: Owns where the documented declarations sit

## External References

- [Go Doc Comments](https://go.dev/doc/comment)
