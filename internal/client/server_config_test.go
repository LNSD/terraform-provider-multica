package client

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestServerVersion_WhenServerReportsVersion_ReturnsIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	c := newClient(t, server.URL)

	//* When
	got, err := c.getServerVersion(t.Context())

	//* Then
	if err != nil {
		t.Fatalf("getServerVersion() error = %v, want nil", err)
	}
	if got != multicatest.ServerVersion {
		t.Errorf("getServerVersion() = %q, want %q", got, multicatest.ServerVersion)
	}
}
