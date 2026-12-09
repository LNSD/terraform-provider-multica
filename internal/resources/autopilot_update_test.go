package resources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestAutopilotUpdate_RenameWithOptionalAttributesUnset_SendsOnlyTitleAndAssignee(t *testing.T) {
	//* Given
	c, recorder := newRequestRecorder(t)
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
	expectFields(t, recorder, "title", "assignee_type", "assignee_id")
}

func TestAutopilotCreate_StatusCallFails_StateHoldsCreatedAutopilot(t *testing.T) {
	//* Given
	c := newSecondCallFailingServer(t, map[string]string{
		"POST /api/autopilots": `{"id":"ap1","title":"nightly","assignee_type":"agent","assignee_id":"a1","status":"active","execution_mode":"create_issue"}`,
	})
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
	state := runCreate(t, &autopilotResource{client: c}, &planned, &config)

	//* Then
	if got := stateString(t, state, "id"); got != "ap1" {
		t.Errorf("id in state = %q, want the created autopilot ap1", got)
	}
	if got := stateString(t, state, "status"); got != "active" {
		t.Errorf("status in state = %q, want the server's active", got)
	}
}
