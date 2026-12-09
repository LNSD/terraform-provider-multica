package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAutopilotUpdate_RenameWithOptionalAttributesUnset_SendsOnlyTitleAndAssignee(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PATCH /api/autopilots/ap1", http.StatusOK, client.Autopilot{ID: "ap1", Title: "new"})
	c := newClient(t, server.URL)
	prior := autopilotModel{
		ID:                 types.StringValue("ap1"),
		Title:              types.StringValue("old"),
		Description:        types.StringValue("set in the UI"),
		ProjectID:          types.StringValue("p1"),
		AssigneeType:       types.StringValue("agent"),
		AssigneeID:         types.StringValue("a1"),
		Status:             types.StringValue("paused"),
		ExecutionMode:      types.StringValue("run_only"),
		IssueTitleTemplate: types.StringValue("set in the UI"),
		DeletionProtection: types.BoolValue(false),
	}
	planned := prior
	planned.Title = types.StringValue("new")
	config := planned
	config.ID = types.StringNull()
	config.Description = types.StringNull()
	config.ProjectID = types.StringNull()
	config.AssigneeType = types.StringNull()
	config.Status = types.StringNull()
	config.ExecutionMode = types.StringNull()
	config.IssueTitleTemplate = types.StringNull()
	config.DeletionProtection = types.BoolNull()

	//* When
	runUpdate(t, &autopilotResource{client: c}, &prior, &planned, &config)

	//* Then
	// The assignee is always sent: the server requires it on every update.
	expectWrite(t, server, http.MethodPatch, "/api/autopilots/ap1", "title", "assignee_type", "assignee_id")
}

func TestAutopilotCreate_StatusCallFails_StateHoldsCreatedAutopilot(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("POST /api/autopilots", http.StatusOK, client.Autopilot{
		ID: "ap1", Title: "nightly", AssigneeType: "agent", AssigneeID: "a1", Status: "active", ExecutionMode: "create_issue",
	})
	server.AnswerJSON("PATCH /api/autopilots/ap1", http.StatusBadRequest, nil)
	c := newClient(t, server.URL)
	planned := autopilotModel{
		ID:                 types.StringUnknown(),
		Title:              types.StringValue("nightly"),
		Description:        types.StringUnknown(),
		ProjectID:          types.StringUnknown(),
		AssigneeType:       types.StringValue("agent"),
		AssigneeID:         types.StringValue("a1"),
		Status:             types.StringValue("paused"),
		ExecutionMode:      types.StringUnknown(),
		IssueTitleTemplate: types.StringUnknown(),
		DeletionProtection: types.BoolValue(false),
	}
	config := planned
	config.ID = types.StringNull()
	config.Description = types.StringNull()
	config.ProjectID = types.StringNull()
	config.ExecutionMode = types.StringNull()
	config.IssueTitleTemplate = types.StringNull()
	config.DeletionProtection = types.BoolNull()

	//* When
	resp := runCreate(t, &autopilotResource{client: c}, &planned, &config)
	state := resp.State

	//* Then
	if !resp.Diagnostics.HasError() {
		t.Error("Create reported no error, want the failed call reported")
	}
	if got := stateString(t, state, "id"); got != "ap1" {
		t.Errorf("id in state = %q, want the created autopilot ap1", got)
	}
	if got := stateString(t, state, "status"); got != "active" {
		t.Errorf("status in state = %q, want the server's active", got)
	}
}
