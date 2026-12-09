package client

import (
	"net/http"
	"testing"
)

func TestServerVersion_WhenServerReportsVersion_ReturnsIt(t *testing.T) {
	//* Given
	var path string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		respond(t, w, http.StatusOK, `{"server_version":"v0.14.1"}`)
	})

	//* When
	got, err := c.getServerVersion(t.Context())

	//* Then
	if err != nil {
		t.Fatalf("getServerVersion() error = %v, want nil", err)
	}
	if got != "v0.14.1" {
		t.Errorf("getServerVersion() = %q, want %q", got, "v0.14.1")
	}
	if path != "/api/config" {
		t.Errorf("path = %q, want %q", path, "/api/config")
	}
}
