---
name: "tf-provider-config"
description: "Provider block attributes server_url, token, workspace and max_retries, each with a MULTICA_* environment fallback and a missing-value diagnostic. Load when changing the provider schema or Configure"
type: "core"
scope: "global"
---

# Provider Configuration

**MANDATORY for the provider block in the project**

## 1. Every Setting Has an Environment Fallback

Each provider attribute falls back to an environment variable when it is null or unknown in the
configuration:

| Attribute | Environment variable | Notes |
|---|---|---|
| `server_url` | `MULTICA_SERVER_URL` | Base URL of the Multica server |
| `token` | `MULTICA_TOKEN` | Personal access token (`mul_...`), `Sensitive` |
| `workspace` | `MULTICA_WORKSPACE` | Workspace the provider manages |
| `max_retries` | `MULTICA_MAX_RETRIES` | Optional; the client's default applies when both are unset |

The attribute's `Description` names its variable, so the generated docs state the fallback.

## 2. A Missing Setting Is an Attribute Error

After the fallback, `Configure` reports every empty required setting as an attribute error that names both the
attribute and its variable, and returns before building the client.

```go
// ❌ Bad — an empty token reaches the first API call and surfaces as a 401 on some resource
config.Token = valueOrEnv(model.Token, "MULTICA_TOKEN")
resp.ResourceData = &config
```

```go
// ✅ Good — the user learns at configure time which setting to provide, and where
if config.Token == "" {
	resp.Diagnostics.AddAttributeError(
		path.Root("token"),
		"Missing token",
		"Set the token attribute in the provider block or the MULTICA_TOKEN environment variable.",
	)
	return
}
```

## Checklist

- [ ] Each provider attribute falls back to its `MULTICA_*` variable when null or unknown
- [ ] Each attribute's `Description` names its variable
- [ ] `Configure` reports each empty setting as an attribute error naming attribute and variable
- [ ] `token` is `Sensitive`

## References

- [tf-attrs-sensitive](tf-attrs-sensitive.md) - Related: Owns why `token` is sensitive and never logged
