//go:build e2e

// Package e2e applies Terraform configurations with the provider against a
// disposable Multica server and checks the result through the upstream
// `multica` CLI, never through the provider's own client.
//
// Run it with `just test-e2e`. It needs Docker, and MULTICA_E2E_CLI set to a
// `multica` binary of the release in internal/client/UPSTREAM_VERSION.
package e2e
