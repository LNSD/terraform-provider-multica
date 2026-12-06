---
name: "go-imports"
description: "Import blocks: one block in three groups (standard library, third-party, this module) as `just go-fmt` writes them, no dot imports, aliases only for collisions. Load when adding or reordering imports"
type: "core"
scope: "global"
---

# Imports

## 1. Three Groups, in Order

A file has one `import ( ... )` block with three groups separated by a blank line: the standard library,
third-party modules, then packages of this module. Each group is sorted, as `just go-fmt` (formatter `gci`) writes it.

```go
// ✅ Good — where an import comes from is visible at a glance
import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)
```

## 2. No Dot Imports, Aliases Only for Collisions

Never use a dot import: the reader can no longer tell which package a name comes from. Alias an import
only when two packages share a name, and name the alias after what it distinguishes, as in
`resourceschema` and `datasourceschema` for the framework's two `schema` packages.

## Checklist

- [ ] One import block: standard library, third-party, this module, blank line between (formatter `gci`)
- [ ] No dot imports
- [ ] Aliases exist only to resolve a name collision and say what they distinguish

## References

- [go-packages](go-packages.md) - Related: Owns which packages may import which
