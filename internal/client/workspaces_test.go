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

func TestWorkspaceSettingsPRMergeStatus_ReadsAsTheServerDoes(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		want     string
	}{
		{"empty document", `{}`, "done"},
		{"stored choice", `{"pr_merge_status":"in_review"}`, "in_review"},
		{"stored choice, unnormalized", `{"pr_merge_status":" Done "}`, "done"},
		{"empty choice", `{"pr_merge_status":""}`, "none"},
		{"legacy switch off", `{"pr_auto_complete_enabled":false}`, "none"},
		{"legacy switch on", `{"pr_auto_complete_enabled":true}`, "done"},
		{"legacy switch not a boolean", `{"pr_auto_complete_enabled":"no"}`, "none"},
		{"choice wins over legacy switch", `{"pr_merge_status":"done","pr_auto_complete_enabled":false}`, "done"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			//* Given
			var settings WorkspaceSettings
			if err := json.Unmarshal([]byte(tt.settings), &settings); err != nil {
				t.Fatal(err)
			}

			//* When
			got := settings.PRMergeStatus()

			//* Then
			if got != tt.want {
				t.Errorf("PRMergeStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}
