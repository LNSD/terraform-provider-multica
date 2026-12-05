---
name: "tf-diagnostics"
description: "Diagnostic text: a short sentence-case summary without a trailing period naming what could not be done, a detail of full sentences with the cause and what the user can do, attribute errors for configuration problems. Load when adding an error or warning diagnostic"
type: "core"
scope: "global"
---

# Diagnostics

**MANDATORY for ALL diagnostics the provider reports**

## 1. Summary and Detail Have Different Jobs

A diagnostic is what a Terraform user reads, so unlike a Go error string it is written in sentences.

| Part | Form | Holds |
|---|---|---|
| Summary | Sentence case, a few words, no trailing period | What could not be done: `Unable to read agent`, `Missing token` |
| Detail | One or more full sentences, each ending in a period | The cause, including the wrapped error text, and what the user can do about it |

```go
// ❌ Bad — the summary is the raw error, and the detail repeats it with nothing actionable
resp.Diagnostics.AddError(err.Error(), "error: "+err.Error())
```

```go
// ✅ Good — the summary says what failed, the detail says why and what to try
resp.Diagnostics.AddError(
	"Unable to read agent",
	fmt.Sprintf("Reading agent %q from Multica failed: %s. Check that the token can access the workspace.", id, err),
)
```

## 2. Configuration Problems Point at the Attribute

A problem with a value the user wrote is reported with `AddAttributeError` or `AddAttributeWarning` on the
attribute's path, so Terraform underlines the offending line. `AddError` is for failures that belong to no
single attribute, such as an API call.

## 3. Never Put a Secret in a Diagnostic

A diagnostic's text ends up in CI logs. Name the attribute that holds a secret, never its value.

## Checklist

- [ ] Summary is sentence case, short, without a trailing period, and names what could not be done
- [ ] Detail is full sentences ending in periods, with the cause and a next step
- [ ] Configuration problems use attribute diagnostics on the attribute's path
- [ ] No diagnostic contains a secret value

## References

- [tf-attrs-sensitive](tf-attrs-sensitive.md) - Related: Owns which values are secrets
- [tf-provider-config](tf-provider-config.md) - Related: Owns the missing-setting attribute errors

## External References

- [Terraform Plugin Framework — Diagnostics](https://developer.hashicorp.com/terraform/plugin/framework/diagnostics)
