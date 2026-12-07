package client

import (
	_ "embed"
	"strings"

	"github.com/hashicorp/go-version"
)

// This file holds the supported-version policy. The call that asks a server
// for its version is in server_config.go.

// upstreamVersion is the Multica release this client was written against
// and is checked against in CI (see upstream_contract_test.go). Bump it, and fix
// whatever the contract test reports, when moving to a newer release.
//
//go:embed UPSTREAM_VERSION
var upstreamVersion string

// minimumServerVersion is the oldest Multica release the client supports:
// the first release of the oldest of the three supported release lines (see
// "Supported Multica versions" in AGENTS.md). scripts/upstream-versions.sh
// fails in CI when this file is out of step with that policy.
//
//go:embed MINIMUM_SERVER_VERSION
var minimumServerVersion string

// minimumSupported and upstreamSupported are the two ends of the supported
// range, parsed once from the embedded files. A malformed file makes the
// package panic as it loads, so every test run catches it.
var (
	minimumSupported  = version.Must(version.NewVersion(strings.TrimSpace(minimumServerVersion)))
	upstreamSupported = version.Must(version.NewVersion(strings.TrimSpace(upstreamVersion)))
)

// UpstreamVersion returns the Multica release this client targets.
//
// Exported for the provider, which is to warn at Configure when the server
// is outside the supported range; nothing outside this package calls it yet.
func UpstreamVersion() string {
	return strings.TrimSpace(upstreamVersion)
}

// MinimumServerVersion returns the oldest Multica release the client supports.
//
// Exported for the provider, which is to warn at Configure when the server
// is outside the supported range; nothing outside this package calls it yet.
func MinimumServerVersion() string {
	return strings.TrimSpace(minimumServerVersion)
}

// Compatibility is how a server version relates to the supported range.
//
// Exported for the provider, which is to warn at Configure when the server
// is outside the supported range; nothing outside this package calls it yet.
type Compatibility int

const (
	// CompatibilityUnknown: the server reported no version, or one that is
	// not a semantic version.
	CompatibilityUnknown Compatibility = iota
	// CompatibilitySupported: between MinimumServerVersion and
	// UpstreamVersion, inclusive.
	CompatibilitySupported
	// CompatibilityTooOld: older than MinimumServerVersion.
	CompatibilityTooOld
	// CompatibilityNewer: newer than UpstreamVersion. It may work, but has
	// not been checked against the client.
	CompatibilityNewer
)

// CheckServerVersion places serverVersion in the supported range.
//
// Exported for the provider, which is to warn at Configure when the server
// is outside the supported range; nothing outside this package calls it yet.
func CheckServerVersion(serverVersion string) Compatibility {
	server, err := version.NewVersion(serverVersion)
	if err != nil {
		return CompatibilityUnknown
	}

	if server.LessThan(minimumSupported) {
		return CompatibilityTooOld
	}
	if server.GreaterThan(upstreamSupported) {
		return CompatibilityNewer
	}
	return CompatibilitySupported
}

// Supports reports whether the server has what came in release since, the
// release of an //upstream:since directive. A server whose version is
// unknown, such as a development build, is assumed to have it.
func (c *Client) Supports(since string) bool {
	server, err := version.NewVersion(c.serverVersion)
	if err != nil {
		return true
	}
	return !server.LessThan(version.Must(version.NewVersion(since)))
}
