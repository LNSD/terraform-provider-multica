package client

import (
	"testing"

	"github.com/hashicorp/go-version"
)

func TestUpstreamVersion_ComparedToMinimum_IsNotOlder(t *testing.T) {
	//* Given
	minimum := version.Must(version.NewVersion(MinimumServerVersion()))

	//* When
	upstream, err := version.NewVersion(UpstreamVersion())

	//* Then
	if err != nil {
		t.Fatalf("UpstreamVersion() = %q, want a semantic version", UpstreamVersion())
	}
	if upstream.LessThan(minimum) {
		t.Errorf("UpstreamVersion() = %s, want at least MinimumServerVersion() %s", upstream, minimum)
	}
}

func TestCheckServerVersion_WithEmptyVersion_ReturnsUnknown(t *testing.T) {
	//* Given
	serverVersion := ""

	//* When
	got := CheckServerVersion(serverVersion)

	//* Then
	if got != CompatibilityUnknown {
		t.Errorf("CheckServerVersion(%q) = %d, want CompatibilityUnknown", serverVersion, got)
	}
}

func TestCheckServerVersion_WithDevBuild_ReturnsUnknown(t *testing.T) {
	//* Given
	serverVersion := "dev"

	//* When
	got := CheckServerVersion(serverVersion)

	//* Then
	if got != CompatibilityUnknown {
		t.Errorf("CheckServerVersion(%q) = %d, want CompatibilityUnknown", serverVersion, got)
	}
}

func TestCheckServerVersion_BelowMinimum_ReturnsTooOld(t *testing.T) {
	//* Given
	serverVersion := "v0.1.0"

	//* When
	got := CheckServerVersion(serverVersion)

	//* Then
	if got != CompatibilityTooOld {
		t.Errorf("CheckServerVersion(%q) = %d, want CompatibilityTooOld", serverVersion, got)
	}
}

func TestCheckServerVersion_AtMinimum_ReturnsSupported(t *testing.T) {
	//* Given
	serverVersion := MinimumServerVersion()

	//* When
	got := CheckServerVersion(serverVersion)

	//* Then
	if got != CompatibilitySupported {
		t.Errorf("CheckServerVersion(%q) = %d, want CompatibilitySupported", serverVersion, got)
	}
}

func TestCheckServerVersion_AtUpstreamVersion_ReturnsSupported(t *testing.T) {
	//* Given
	serverVersion := UpstreamVersion()

	//* When
	got := CheckServerVersion(serverVersion)

	//* Then
	if got != CompatibilitySupported {
		t.Errorf("CheckServerVersion(%q) = %d, want CompatibilitySupported", serverVersion, got)
	}
}

func TestCheckServerVersion_AboveUpstreamVersion_ReturnsNewer(t *testing.T) {
	//* Given
	serverVersion := "v99.0.0"

	//* When
	got := CheckServerVersion(serverVersion)

	//* Then
	if got != CompatibilityNewer {
		t.Errorf("CheckServerVersion(%q) = %d, want CompatibilityNewer", serverVersion, got)
	}
}
