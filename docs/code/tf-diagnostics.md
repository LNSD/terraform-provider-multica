---
name: "tf-diagnostics"
description: "Diagnostic text: a short sentence-case summary without a trailing period naming what could not be done, a detail of full sentences with the cause and what the user can do, one wording per kind of failure across resources, attribute errors for configuration problems. Load when adding an error or warning diagnostic"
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

Every argument of the call goes on its own line, as above, so each part is read and changed alone.

## 2. The Same Failure Reads the Same

A user meets the same failure in many resources, so its sentence differs only in what it names.

| Failure | Summary | Detail |
|---|---|---|
| An API call failed | `Unable to <verb> <object>` | `<Doing> <object> %q ... failed: %s.`, then what the user can do |
| A destroy that archives failed | `Unable to delete <object>` | `Archiving <object> %q in Multica failed: %s.` |
| Whitespace around a value | `Invalid <object> <attribute>` | `The <attribute> starts or ends with whitespace, which Multica removes. Remove it from the configuration.` |
| A value too long, or empty | `Invalid <object> <attribute>` | `The <attribute> is %d characters long. Multica accepts 1 to %d.`, or `at most %d` where empty is allowed |

- A failed call names its object by ID, quoted with `%q`. A create has no ID yet and names the object by
  its name; an object the configuration identifies by another value, such as an email, is named by that value.
- The wrapped error is never the whole detail: it follows the sentence that says what the provider was doing.
- A destroy that archives the object says delete in its summary, which is what the user asked for, and
  archiving in its detail. A destroy that ends a relation or clears a setting names that action, such as
  `Unable to detach label`.
- A whitespace error quotes a short value after the attribute, such as a name, title or URL:
  `The name %q starts or ends ...`. It leaves out a long text, such as a description.
- A sentence about a value that several resources check comes from one helper.

```go
// ❌ Bad — the wrapped error is the whole detail, and the summary names the call instead of the destroy
resp.Diagnostics.AddError("Unable to archive agent", err.Error())
```

```go
// ✅ Good — the destroy is what failed, and the detail says which agent and why
resp.Diagnostics.AddError(
	"Unable to delete agent",
	fmt.Sprintf("Archiving agent %q in Multica failed: %s.", id, err),
)
```

## 3. Configuration Problems Point at the Attribute

A problem with a value the user wrote is reported with `AddAttributeError` or `AddAttributeWarning` on the
attribute's path, so Terraform underlines the offending line. `AddError` is for failures that belong to no
single attribute, such as an API call.

## 4. Never Put a Secret in a Diagnostic

A diagnostic's text ends up in CI logs. Name the attribute that holds a secret, never its value.

## Checklist

- [ ] Summary is sentence case, short, without a trailing period, and names what could not be done
- [ ] Detail is full sentences ending in periods, with the cause and a next step
- [ ] A failure another resource also reports uses the same sentence, with the object named by its quoted ID
- [ ] Each argument of the diagnostic call is on its own line
- [ ] Configuration problems use attribute diagnostics on the attribute's path
- [ ] No diagnostic contains a secret value

## References

- [tf-attrs-sensitive](tf-attrs-sensitive.md) - Related: Owns which values are secrets
- [tf-provider-config](tf-provider-config.md) - Related: Owns the missing-setting attribute errors

## External References

- [Terraform Plugin Framework — Diagnostics](https://developer.hashicorp.com/terraform/plugin/framework/diagnostics)
