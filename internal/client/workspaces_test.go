package client

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestWorkspacesSetRepos_WithNil_SendsEmptyList(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/workspaces/ws-1", http.StatusOK, Workspace{ID: "ws-1"})
	c := newClient(t, server.URL)

	//* When
	err := c.Workspaces.SetRepos(t.Context(), nil)

	//* Then
	if err != nil {
		t.Fatalf("SetRepos() error = %v, want nil", err)
	}
	// The server ignores a null list, which would keep every repository.
	if body := string(server.Requests()[0].Body); body != `{"repos":[]}` {
		t.Errorf("request body = %s, want {\"repos\":[]}", body)
	}
}

func TestWorkspaceSettingsPRMergeStatus_WithEmptyDocument_ReturnsDone(t *testing.T) {
	//* Given
	settings := decodeWorkspaceSettings(t, `{}`)

	//* When
	got := settings.PRMergeStatus()

	//* Then
	if got != "done" {
		t.Errorf("PRMergeStatus() = %q, want %q", got, "done")
	}
}

func TestWorkspaceSettingsPRMergeStatus_WithStoredChoice_ReturnsIt(t *testing.T) {
	//* Given
	settings := decodeWorkspaceSettings(t, `{"pr_merge_status":"in_review"}`)

	//* When
	got := settings.PRMergeStatus()

	//* Then
	if got != "in_review" {
		t.Errorf("PRMergeStatus() = %q, want %q", got, "in_review")
	}
}

func TestWorkspaceSettingsPRMergeStatus_WithUnnormalizedChoice_ReturnsItNormalized(t *testing.T) {
	//* Given
	settings := decodeWorkspaceSettings(t, `{"pr_merge_status":" Done "}`)

	//* When
	got := settings.PRMergeStatus()

	//* Then
	if got != "done" {
		t.Errorf("PRMergeStatus() = %q, want %q", got, "done")
	}
}

func TestWorkspaceSettingsPRMergeStatus_WithEmptyChoice_ReturnsNone(t *testing.T) {
	//* Given
	settings := decodeWorkspaceSettings(t, `{"pr_merge_status":""}`)

	//* When
	got := settings.PRMergeStatus()

	//* Then
	if got != "none" {
		t.Errorf("PRMergeStatus() = %q, want %q", got, "none")
	}
}

func TestWorkspaceSettingsPRMergeStatus_WithLegacySwitchOff_ReturnsNone(t *testing.T) {
	//* Given
	settings := decodeWorkspaceSettings(t, `{"pr_auto_complete_enabled":false}`)

	//* When
	got := settings.PRMergeStatus()

	//* Then
	if got != "none" {
		t.Errorf("PRMergeStatus() = %q, want %q", got, "none")
	}
}

func TestWorkspaceSettingsPRMergeStatus_WithLegacySwitchOn_ReturnsDone(t *testing.T) {
	//* Given
	settings := decodeWorkspaceSettings(t, `{"pr_auto_complete_enabled":true}`)

	//* When
	got := settings.PRMergeStatus()

	//* Then
	if got != "done" {
		t.Errorf("PRMergeStatus() = %q, want %q", got, "done")
	}
}

func TestWorkspaceSettingsPRMergeStatus_WithLegacySwitchNotABoolean_ReturnsNone(t *testing.T) {
	//* Given
	settings := decodeWorkspaceSettings(t, `{"pr_auto_complete_enabled":"no"}`)

	//* When
	got := settings.PRMergeStatus()

	//* Then
	if got != "none" {
		t.Errorf("PRMergeStatus() = %q, want %q", got, "none")
	}
}

func TestWorkspaceSettingsPRMergeStatus_WithChoiceAndLegacySwitch_ReturnsTheChoice(t *testing.T) {
	//* Given
	settings := decodeWorkspaceSettings(t, `{"pr_merge_status":"done","pr_auto_complete_enabled":false}`)

	//* When
	got := settings.PRMergeStatus()

	//* Then
	if got != "done" {
		t.Errorf("PRMergeStatus() = %q, want %q", got, "done")
	}
}

// decodeWorkspaceSettings decodes document as the server's settings JSON.
func decodeWorkspaceSettings(t *testing.T, document string) WorkspaceSettings {
	t.Helper()
	var settings WorkspaceSettings
	if err := json.Unmarshal([]byte(document), &settings); err != nil {
		t.Fatalf("decoding %s: %v", document, err)
	}
	return settings
}
