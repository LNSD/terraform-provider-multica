package client

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestWorkspacesSetRepos_WithNil_SendsEmptyList(t *testing.T) {
	//* Given
	var body string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		body = string(raw)
		respond(t, w, http.StatusOK, `{"id":"ws-1"}`)
	})

	//* When
	err := c.Workspaces.SetRepos(context.Background(), nil)

	//* Then
	if err != nil {
		t.Fatalf("SetRepos() error = %v, want nil", err)
	}
	// The server ignores a null list, which would keep every repository.
	if body != `{"repos":[]}` {
		t.Errorf("request body = %s, want {\"repos\":[]}", body)
	}
}
