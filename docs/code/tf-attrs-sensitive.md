---
name: "tf-attrs-sensitive"
description: "Marking secrets (tokens, env values, MCP config) Sensitive and keeping them out of logs and diagnostics. Load when adding an attribute that holds a secret, or logging in a resource or the provider"
type: "core"
scope: "global"
---

# Sensitive Attributes

**MANDATORY for ALL attributes that hold a secret**

## 1. Secrets Are Marked Sensitive

Every attribute that can hold a secret sets `Sensitive: true`: tokens, env values, MCP configuration.
Terraform then redacts it in plan output. When in doubt whether a user may put a secret there, mark it.

```go
// ❌ Bad — an env map holds API keys, and every plan prints them to the CI log
"env": schema.MapAttribute{
	ElementType: types.StringType,
	Optional:    true,
},
```

```go
// ✅ Good — plan output shows (sensitive value)
"env": schema.MapAttribute{
	ElementType: types.StringType,
	Optional:    true,
	Sensitive:   true,
},
```

## 2. Secrets Never Reach Logs or Diagnostics

Never pass a secret to `tflog`, `fmt.Print*` or a diagnostic message. Log the attribute's name, or the
identifier of the object it belongs to, never its value.

```go
// ❌ Bad — TF_LOG=DEBUG writes the token into the log file
tflog.Debug(ctx, "configuring client", map[string]any{"token": config.Token})
```

```go
// ✅ Good — the log says what happened without the value
tflog.Debug(ctx, "configuring client", map[string]any{"server_url": config.ServerURL})
```

## 3. Secrets Keep the Base Type

A Sensitive attribute, write-only ones included, keeps the framework's base type. A custom type whose value
implements `xattr.ValidateableAttribute`, such as `jsontypes.Normalized` or `jsontypes.Exact`, validates
itself and may quote the value in its diagnostic, and `Sensitive` does not redact diagnostic text. Validate
the attribute in the resource instead, with a message that does not quote it.
`TestSchemas_SensitiveAttributes_KeepBaseType` in `internal/provider` fails on any attribute that breaks this.

```go
// ❌ Bad — a malformed document prints in full: "Given Value: {\"token\": \"...\""
"mcp_config": schema.StringAttribute{
	CustomType: jsontypes.NormalizedType{},
	Optional:   true,
	Sensitive:  true,
},
```

```go
// ✅ Good — the base type, checked in ValidateConfig without quoting the value
if isKnown(mcpConfig) && !json.Valid([]byte(mcpConfig.ValueString())) {
	resp.Diagnostics.AddAttributeError(mcpConfigPath, "Invalid MCP configuration",
		"The MCP configuration is not a valid JSON document. Write it with jsonencode.")
}
```

## Checklist

- [ ] Every attribute that can hold a secret sets `Sensitive: true`
- [ ] No secret value is passed to `tflog`, `fmt.Print*` or a diagnostic
- [ ] No Sensitive attribute uses a custom type that validates itself (`jsontypes.Normalized`)

## References

- [tf-attrs](tf-attrs.md) - Extends: Owns how the attribute itself is modelled
- [tf-provider-config](tf-provider-config.md) - Related: Owns the provider token, the first secret of the provider

## External References

- [Terraform Plugin Framework — Sensitive attributes](https://developer.hashicorp.com/terraform/plugin/framework/handling-data/attributes/string#sensitive)
