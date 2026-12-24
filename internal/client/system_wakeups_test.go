package client

import (
	"net/http"
	"strings"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestSystemWakeupsGet_WithListedRule_ReturnsIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/system-wakeups", http.StatusOK, []SystemWakeup{{Rule: "other"}, {Rule: "child_done"}})
	c := newClient(t, server.URL)

	//* When
	got, err := c.SystemWakeups.Get(t.Context(), "child_done")

	//* Then
	if err != nil {
		t.Fatalf("SystemWakeups.Get() error = %v, want nil", err)
	}
	if got.Rule != "child_done" {
		t.Errorf("SystemWakeups.Get().Rule = %q, want %q", got.Rule, "child_done")
	}
}

func TestSystemWakeupsGet_WithUnlistedRule_ReturnsNotFoundNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/system-wakeups", http.StatusOK, []SystemWakeup{{Rule: "other"}})
	c := newClient(t, server.URL)

	//* When
	_, err := c.SystemWakeups.Get(t.Context(), "child_done")

	//* Then
	if !IsNotFound(err) {
		t.Fatalf("SystemWakeups.Get() error = %v, want a 404", err)
	}
	if want := `get system wakeup "child_done": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("SystemWakeups.Get() error = %q, want prefix %q", err, want)
	}
}

func TestSystemWakeupsGet_WhenListFails_ReturnsErrorNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/system-wakeups", http.StatusForbidden, errorBody{Error: "forbidden"})
	c := newClient(t, server.URL)

	//* When
	_, err := c.SystemWakeups.Get(t.Context(), "child_done")

	//* Then
	if err == nil || IsNotFound(err) {
		t.Fatalf("SystemWakeups.Get() error = %v, want the list's 403", err)
	}
	if want := `get system wakeup "child_done": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("SystemWakeups.Get() error = %q, want prefix %q", err, want)
	}
}
