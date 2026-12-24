package client

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestIssueStatusesGetActive_WithListedID_ReturnsIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/issue-statuses", http.StatusOK, map[string][]IssueStatus{"statuses": {{ID: "s-0"}, {ID: "s-1"}}})
	c := newClient(t, server.URL)

	//* When
	got, err := c.IssueStatuses.GetActive(t.Context(), IssueStatusID("S-1"))

	//* Then
	if err != nil {
		t.Fatalf("IssueStatuses.GetActive() error = %v, want nil", err)
	}
	if got.ID != "s-1" {
		t.Errorf("IssueStatuses.GetActive().ID = %q, want %q", got.ID, "s-1")
	}
}

func TestIssueStatusesGetActive_WithUnlistedID_ReturnsNotFoundNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/issue-statuses", http.StatusOK, map[string][]IssueStatus{"statuses": {{ID: "s-0"}}})
	c := newClient(t, server.URL)

	//* When
	_, err := c.IssueStatuses.GetActive(t.Context(), IssueStatusID("S-1"))

	//* Then
	if !IsNotFound(err) {
		t.Fatalf("IssueStatuses.GetActive() error = %v, want a 404", err)
	}
	if want := `get active issue status "S-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("IssueStatuses.GetActive() error = %q, want prefix %q", err, want)
	}
}

func TestIssueStatusesGetActive_WithArchivedStatus_ReturnsNotFoundNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/issue-statuses", http.StatusOK, map[string][]IssueStatus{"statuses": {{ID: "s-1", ArchivedAt: new(time.Time)}}})
	c := newClient(t, server.URL)

	//* When
	_, err := c.IssueStatuses.GetActive(t.Context(), IssueStatusID("S-1"))

	//* Then
	if !IsNotFound(err) {
		t.Fatalf("IssueStatuses.GetActive() error = %v, want a 404", err)
	}
	if want := `get active issue status "S-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("IssueStatuses.GetActive() error = %q, want prefix %q", err, want)
	}
}

func TestIssueStatusesGetActive_WhenListFails_ReturnsErrorNamingIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/issue-statuses", http.StatusForbidden, errorBody{Error: "forbidden"})
	c := newClient(t, server.URL)

	//* When
	_, err := c.IssueStatuses.GetActive(t.Context(), IssueStatusID("S-1"))

	//* Then
	if err == nil || IsNotFound(err) {
		t.Fatalf("IssueStatuses.GetActive() error = %v, want the list's 403", err)
	}
	if want := `get active issue status "S-1": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("IssueStatuses.GetActive() error = %q, want prefix %q", err, want)
	}
}
