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
	got, err := c.ServerConfig.getVersion(t.Context())

	//* Then
	if err != nil {
		t.Fatalf("ServerConfig.getVersion() error = %v, want nil", err)
	}
	if got != multicatest.ServerVersion {
		t.Errorf("ServerConfig.getVersion() = %q, want %q", got, multicatest.ServerVersion)
	}
}

func TestServerConfigLoadVersion_WhenServerReportsVersion_KeepsItOnClient(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	c := newClient(t, server.URL)

	//* When
	err := c.ServerConfig.LoadVersion(t.Context())

	//* Then
	if err != nil {
		t.Fatalf("ServerConfig.LoadVersion() error = %v, want nil", err)
	}
	if got := c.ServerVersion(); got != multicatest.ServerVersion {
		t.Errorf("Client.ServerVersion() = %q, want %q", got, multicatest.ServerVersion)
	}
}
