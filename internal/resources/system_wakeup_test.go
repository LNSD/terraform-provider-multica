package resources

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestSystemWakeupDelete_WithRuleInState_WarnsAndSendsNothing(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	object := &systemWakeupResource{client: newClient(t, server.URL)}
	var schemaResp resource.SchemaResponse
	object.Schema(t.Context(), resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(t.Context(), &systemWakeupModel{WorkspaceID: types.StringValue("w"), Rule: types.StringValue("child_done")})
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
	if want := "Wakeup rule left unchanged in Multica"; warning.Summary() != want {
		t.Errorf("Delete() warning summary = %q, want %q", warning.Summary(), want)
	}
	if want := `"child_done" of workspace "w"`; !strings.Contains(warning.Detail(), want) {
		t.Errorf("Delete() warning detail = %q, want it to contain %q", warning.Detail(), want)
	}
}

func TestSystemWakeupApply_WithWriteRefused_LetsSettingsUpdateProceed(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	multicaClient := newClient(t, server.URL)
	rule := &systemWakeupResource{client: multicaClient}
	settings := &workspaceSettingsResource{client: multicaClient}
	server.AnswerJSON("GET /api/system-wakeups", http.StatusOK, []client.SystemWakeup{{Rule: "child_done", Enabled: true}})
	server.AnswerJSON("PUT /api/system-wakeups/child_done", http.StatusForbidden, nil)
	server.AnswerJSON("GET /api/workspaces/w", http.StatusOK, client.Workspace{ID: "w"})
	server.AnswerJSON("PUT /api/workspaces/w", http.StatusOK, client.Workspace{ID: "w"})
	config := systemWakeupModel{Rule: types.StringValue("child_done"), Enabled: types.BoolValue(false)}

	//* When
	_, diags := rule.apply(t.Context(), config)

	//* Then
	if !diags.HasError() {
		t.Error("apply() returned no error, want the refused write reported")
	}
	settingsDiags := make(chan diag.Diagnostics, 1)
	go func() {
		_, diags := settings.apply(t.Context(), workspaceSettingsModel{PRMergeStatus: types.StringValue("in_review")})
		settingsDiags <- diags
	}()
	select {
	case diags := <-settingsDiags:
		if diags.HasError() {
			t.Errorf("settings apply() diagnostics = %v, want none", diags)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("settings apply() still waits 5s after the refused rule write, want it to proceed")
	}
	requests := server.Requests()
	if last := requests[len(requests)-1]; last.Method != http.MethodPut || last.Path != "/api/workspaces/w" {
		t.Errorf("last request = %s %s, want PUT /api/workspaces/w", last.Method, last.Path)
	}
}

func TestApplySystemWakeup_WithCustomizedIssues_StoresTheirCount(t *testing.T) {
	//* Given
	rule := &client.SystemWakeup{Rule: "child_done", Customized: 2}
	var model systemWakeupModel

	//* When
	applySystemWakeup(&model, rule)

	//* Then
	if want := types.Int64Value(2); !model.Customized.Equal(want) {
		t.Errorf("applySystemWakeup() customized = %s, want %s", model.Customized, want)
	}
}

func TestSystemWakeupUpdate_WithStateOfAnotherWorkspace_WritesNothing(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/system-wakeups", http.StatusOK, []client.SystemWakeup{{Rule: "child_done", Enabled: true}})
	object := &systemWakeupResource{client: newClient(t, server.URL)}
	prior := systemWakeupModel{WorkspaceID: types.StringValue("ws-a"), Rule: types.StringValue("child_done"), Enabled: types.BoolValue(true)}
	planned := systemWakeupModel{WorkspaceID: types.StringValue("ws-a"), Rule: types.StringValue("child_done"), Enabled: types.BoolValue(false)}

	//* When
	resp := runUpdate(t, object, &prior, &planned, &planned)

	//* Then
	expectOtherWorkspaceRefused(t, server, resp)
}

func TestSystemWakeupModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSystemWakeupResource()

	//* When
	diags := readNullStateInto(t, object, &systemWakeupModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("systemWakeupModel does not match the schema: %v", diags)
	}
}
