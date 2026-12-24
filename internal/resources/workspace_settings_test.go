package resources

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestWorkspaceSettingsDelete_WithWorkspaceInState_WarnsAndSendsNothing(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	object := &workspaceSettingsResource{client: newClient(t, server.URL)}
	var schemaResp resource.SchemaResponse
	object.Schema(t.Context(), resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(t.Context(), &workspaceSettingsModel{ID: types.StringValue("w")})
	if diags.HasError() {
		t.Fatalf("state.Set() = %v", diags)
	}
	resp := resource.DeleteResponse{State: state}

	//* When
	object.Delete(t.Context(), resource.DeleteRequest{State: state}, &resp)

	//* Then
	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("Delete() sent %d requests, want none", len(requests))
	}
	if resp.Diagnostics.HasError() || resp.Diagnostics.WarningsCount() != 1 {
		t.Fatalf("Delete() diagnostics = %v, want one warning", resp.Diagnostics)
	}
	warning := resp.Diagnostics.Warnings()[0]
	if want := "Workspace settings left unchanged in Multica"; warning.Summary() != want {
		t.Errorf("Delete() warning summary = %q, want %q", warning.Summary(), want)
	}
	if want := `workspace "w"`; !strings.Contains(warning.Detail(), want) {
		t.Errorf("Delete() warning detail = %q, want it to contain %q", warning.Detail(), want)
	}
}

// As Multica does, the fake replaces the whole settings document on a
// workspace write and changes only the rule's key on a rule write.
func TestWorkspaceSettingsApply_WithRuleUpdatedMeanwhile_KeepsBothChanges(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	multicaClient := newClient(t, server.URL)
	settings := &workspaceSettingsResource{client: multicaClient}
	rule := &systemWakeupResource{client: multicaClient}
	var mutex sync.Mutex
	stored := client.WorkspaceSettings{}
	settingsRead := make(chan struct{})
	ruleStored := make(chan struct{})
	ruleDiags := make(chan diag.Diagnostics, 1)
	server.Handle("GET /api/workspaces/w", func(w http.ResponseWriter, _ *http.Request) {
		mutex.Lock()
		read := maps.Clone(stored)
		mutex.Unlock()
		close(settingsRead)
		// A rule write that does not wait for the settings write arrives well
		// within the timeout; one that waits cannot arrive before this answer.
		select {
		case <-ruleStored:
		case <-time.After(250 * time.Millisecond):
		}
		_ = json.NewEncoder(w).Encode(client.Workspace{ID: "w", Settings: read})
	})
	server.Handle("PUT /api/workspaces/w", func(w http.ResponseWriter, r *http.Request) {
		var update client.UpdateWorkspaceRequest
		_ = json.NewDecoder(r.Body).Decode(&update)
		mutex.Lock()
		defer mutex.Unlock()
		stored = update.Settings
		_ = json.NewEncoder(w).Encode(client.Workspace{ID: "w", Settings: stored})
	})
	server.AnswerJSON("GET /api/system-wakeups", http.StatusOK, []client.SystemWakeup{{Rule: "child_done", Enabled: true}})
	server.Handle("PUT /api/system-wakeups/child_done", func(w http.ResponseWriter, _ *http.Request) {
		mutex.Lock()
		stored = maps.Clone(stored)
		stored["system_wakeup_child_done"] = json.RawMessage(`false`)
		mutex.Unlock()
		close(ruleStored)
		_ = json.NewEncoder(w).Encode([]client.SystemWakeup{{Rule: "child_done"}})
	})
	go func() {
		<-settingsRead
		_, diags := rule.apply(t.Context(), systemWakeupModel{Rule: types.StringValue("child_done"), Enabled: types.BoolValue(false)})
		ruleDiags <- diags
	}()
	config := workspaceSettingsModel{PRMergeStatus: types.StringValue("in_review")}

	//* When
	_, diags := settings.apply(t.Context(), config)

	//* Then
	diags.Append(<-ruleDiags...)
	if diags.HasError() {
		t.Fatalf("apply() diagnostics = %v, want none", diags)
	}
	mutex.Lock()
	defer mutex.Unlock()
	if got := string(stored["system_wakeup_child_done"]); got != "false" {
		t.Errorf("stored system_wakeup_child_done = %q, want %q", got, "false")
	}
	if got := stored.PRMergeStatus(); got != "in_review" {
		t.Errorf("stored pr_merge_status = %q, want %q", got, "in_review")
	}
}

func TestWorkspaceSettingsApply_WithWriteRefused_LetsRuleUpdateProceed(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	multicaClient := newClient(t, server.URL)
	settings := &workspaceSettingsResource{client: multicaClient}
	rule := &systemWakeupResource{client: multicaClient}
	server.AnswerJSON("GET /api/workspaces/w", http.StatusOK, client.Workspace{ID: "w"})
	server.AnswerJSON("PUT /api/workspaces/w", http.StatusForbidden, nil)
	server.AnswerJSON("GET /api/system-wakeups", http.StatusOK, []client.SystemWakeup{{Rule: "child_done", Enabled: true}})
	server.AnswerJSON("PUT /api/system-wakeups/child_done", http.StatusOK, []client.SystemWakeup{{Rule: "child_done"}})
	config := workspaceSettingsModel{PRMergeStatus: types.StringValue("in_review")}

	//* When
	_, diags := settings.apply(t.Context(), config)

	//* Then
	if !diags.HasError() {
		t.Error("apply() returned no error, want the refused write reported")
	}
	ruleDiags := make(chan diag.Diagnostics, 1)
	go func() {
		_, diags := rule.apply(t.Context(), systemWakeupModel{Rule: types.StringValue("child_done"), Enabled: types.BoolValue(false)})
		ruleDiags <- diags
	}()
	select {
	case diags := <-ruleDiags:
		if diags.HasError() {
			t.Errorf("rule apply() diagnostics = %v, want none", diags)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("rule apply() still waits 5s after the refused settings write, want it to proceed")
	}
	requests := server.Requests()
	if last := requests[len(requests)-1]; last.Method != http.MethodPut || last.Path != "/api/system-wakeups/child_done" {
		t.Errorf("last request = %s %s, want PUT /api/system-wakeups/child_done", last.Method, last.Path)
	}
}

func TestWorkspaceSettingsUpdate_WithStateOfAnotherWorkspace_WritesNothing(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/workspaces/w", http.StatusOK, client.Workspace{ID: "w"})
	object := &workspaceSettingsResource{client: newClient(t, server.URL)}
	prior := workspaceSettingsModel{ID: types.StringValue("ws-a"), Name: types.StringValue("Old")}
	planned := workspaceSettingsModel{ID: types.StringValue("ws-a"), Name: types.StringValue("New")}

	//* When
	resp := runUpdate(t, object, &prior, &planned, &planned)

	//* Then
	expectOtherWorkspaceRefused(t, server, resp)
}

func TestWorkspaceSettingsModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceSettingsResource()

	//* When
	diags := readNullStateInto(t, object, &workspaceSettingsModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("workspaceSettingsModel does not match the schema: %v", diags)
	}
}
