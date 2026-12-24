package client

import (
	"net/http"
	"strings"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestDocFoldersGet_WithListedID_ReturnsIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/docs", http.StatusOK, map[string][]DocFolder{"folders": {{ID: "f-0"}, {ID: "f-1"}}})
	c := newClient(t, server.URL)

	//* When
	got, err := c.DocFolders.Get(t.Context(), DocFolderID("F-1"))

	//* Then
	if err != nil {
		t.Fatalf("DocFolders.Get() error = %v, want nil", err)
	}
	if got.ID != "f-1" {
		t.Errorf("DocFolders.Get().ID = %q, want %q", got.ID, "f-1")
	}
}

func TestDocFoldersGet_WithUnlistedID_ReturnsNotFoundNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/docs", http.StatusOK, map[string][]DocFolder{"folders": {{ID: "f-0"}}})
	c := newClient(t, server.URL)

	//* When
	_, err := c.DocFolders.Get(t.Context(), DocFolderID("F-1"))

	//* Then
	if !IsNotFound(err) {
		t.Fatalf("DocFolders.Get() error = %v, want a 404", err)
	}
	if want := `get doc folder "F-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("DocFolders.Get() error = %q, want prefix %q", err, want)
	}
}

func TestDocFoldersGet_WhenListFails_ReturnsErrorNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/docs", http.StatusForbidden, errorBody{Error: "forbidden"})
	c := newClient(t, server.URL)

	//* When
	_, err := c.DocFolders.Get(t.Context(), DocFolderID("F-1"))

	//* Then
	if err == nil || IsNotFound(err) {
		t.Fatalf("DocFolders.Get() error = %v, want the list's 403", err)
	}
	if want := `get doc folder "F-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("DocFolders.Get() error = %q, want prefix %q", err, want)
	}
}
