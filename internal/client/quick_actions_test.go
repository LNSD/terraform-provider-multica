package client

import (
	"net/http"
	"strings"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestQuickActionsGet_WithListedID_ReturnsIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/quick-actions", http.StatusOK, map[string][]QuickAction{"quick_actions": {{ID: "q-0"}, {ID: "q-1"}}})
	c := newClient(t, server.URL)

	//* When
	got, err := c.QuickActions.Get(t.Context(), QuickActionID("Q-1"))

	//* Then
	if err != nil {
		t.Fatalf("QuickActions.Get() error = %v, want nil", err)
	}
	if got.ID != "q-1" {
		t.Errorf("QuickActions.Get().ID = %q, want %q", got.ID, "q-1")
	}
}

func TestQuickActionsGet_WithUnlistedID_ReturnsNotFoundNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/quick-actions", http.StatusOK, map[string][]QuickAction{"quick_actions": {{ID: "q-0"}}})
	c := newClient(t, server.URL)

	//* When
	_, err := c.QuickActions.Get(t.Context(), QuickActionID("Q-1"))

	//* Then
	if !IsNotFound(err) {
		t.Fatalf("QuickActions.Get() error = %v, want a 404", err)
	}
	if want := `get quick action "Q-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("QuickActions.Get() error = %q, want prefix %q", err, want)
	}
}

func TestQuickActionsGet_WhenListFails_ReturnsErrorNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/quick-actions", http.StatusForbidden, errorBody{Error: "forbidden"})
	c := newClient(t, server.URL)

	//* When
	_, err := c.QuickActions.Get(t.Context(), QuickActionID("Q-1"))

	//* Then
	if err == nil || IsNotFound(err) {
		t.Fatalf("QuickActions.Get() error = %v, want the list's 403", err)
	}
	if want := `get quick action "Q-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("QuickActions.Get() error = %q, want prefix %q", err, want)
	}
}
