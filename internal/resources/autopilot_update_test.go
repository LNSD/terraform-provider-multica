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
