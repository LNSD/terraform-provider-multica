---
name: "code-tf"
description: "Structure template for `docs/code/tf-*.md` code rules. Load when creating or editing a code rule about Terraform resources, data sources, attributes or the provider block"
type: "meta"
scope: "global"
---

# Terraform Code Rule Template

**MANDATORY structure for ALL `docs/code/tf-*.md` documents**

## Structure

A `tf-*` code rule says how this provider models Terraform concepts on top of the Multica API: resources,
data sources, attributes, the provider block. It follows [code.md](code.md) and adds two constraints.

### Frontmatter

| Field | Value | Notes |
|-------|-------|-------|
| `type` | `"core"` | A `tf-*` rule applies to every resource and data source, never to one package |
| `scope` | `"global"` or `"pkg:golang/github.com/hashicorp/terraform-plugin-framework"` | The purl only when the rule is about using the framework itself |

### Body

Rule sections are named by their rules, as in [code.md §5](code.md#5-document-structure). Examples are Go on
the Terraform Plugin Framework, or HCL when the rule is about what a user writes.

#### References (required)

Every `tf-*` rule names its neighbours: the `tf-*` document it refines as `Extends`, siblings as
`Related`, a principle as `Foundation`. A reader arriving from one resource concern finds the others from here.

## References

- [code](code.md) - Extends: Base code corpus spec
