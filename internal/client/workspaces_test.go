package client

import (
	"encoding/json"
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
	err := c.Workspaces.SetRepos(t.Context(), nil)

	//* Then
	if err != nil {
		t.Fatalf("SetRepos() error = %v, want nil", err)
	}
	// The server ignores a null list, which would keep every repository.
	if body != `{"repos":[]}` {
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
