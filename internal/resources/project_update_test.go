package resources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestProjectUpdate_RenameWithOptionalAttributesUnset_SendsOnlyTitleAndVisibility(t *testing.T) {
	//* Given
	c, recorder := newRequestRecorder(t)
	prior := projectModel{
		ID:                    types.StringValue("p1"),
		Title:                 types.StringValue("old"),
		Description:           types.StringValue("set in the UI"),
		Icon:                  types.StringValue("flag"),
		Status:                types.StringValue("in_progress"),
		Priority:              types.StringValue("high"),
		LeadType:              types.StringValue("agent"),
		LeadID:                types.StringValue("a1"),
		StartDate:             types.StringValue("2026-01-01"),
		DueDate:               types.StringValue("2026-02-01"),
		Visibility:            types.StringValue("workspace"),
		MemberIDs:             types.SetValueMust(types.StringType, nil),
		DeletionProtection:    types.BoolValue(false),
		WorkflowID:            types.StringValue("w1"),
		WorkflowStatusMapping: types.MapNull(types.StringType),
	}
	planned := prior
	planned.Title = types.StringValue("new")
	config := projectModel{
		ID:                    types.StringNull(),
		Title:                 types.StringValue("new"),
		Description:           types.StringNull(),
		Icon:                  types.StringNull(),
		Status:                types.StringNull(),
		Priority:              types.StringNull(),
		LeadType:              types.StringNull(),
		LeadID:                types.StringNull(),
		StartDate:             types.StringNull(),
		DueDate:               types.StringNull(),
		Visibility:            types.StringNull(),
		MemberIDs:             types.SetNull(types.StringType),
		DeletionProtection:    types.BoolNull(),
		WorkflowID:            types.StringNull(),
		WorkflowStatusMapping: types.MapNull(types.StringType),
	}

	//* When
	runUpdate(t, &projectResource{client: c}, &prior, &planned, &config)

	//* Then
	// visibility is always sent: the planned value, kept from state.
	expectFields(t, recorder, "title", "visibility")
}

func TestProjectUpdate_MemberReadFails_StateHoldsWrittenTitle(t *testing.T) {
	//* Given
	c := newSecondCallFailingServer(t, map[string]string{
		"PUT /api/projects/p1": `{"id":"p1","title":"new","status":"planned","priority":"none","visibility":"workspace"}`,
	})
	prior := projectModel{
		ID:                    types.StringValue("p1"),
		Title:                 types.StringValue("old"),
		Description:           types.StringValue(""),
		Icon:                  types.StringValue(""),
		Status:                types.StringValue("planned"),
		Priority:              types.StringValue("none"),
		LeadType:              types.StringValue(""),
		LeadID:                types.StringValue(""),
		StartDate:             types.StringValue(""),
		DueDate:               types.StringValue(""),
		Visibility:            types.StringValue("workspace"),
		MemberIDs:             types.SetValueMust(types.StringType, nil),
		DeletionProtection:    types.BoolValue(false),
		WorkflowID:            types.StringValue(""),
		WorkflowStatusMapping: types.MapNull(types.StringType),
	}
	planned := prior
	planned.Title = types.StringValue("new")
	config := prior
	config.ID = types.StringNull()
	config.Title = types.StringValue("new")
	config.Description = types.StringNull()
	config.Icon = types.StringNull()
	config.Status = types.StringNull()
	config.Priority = types.StringNull()
	config.LeadType = types.StringNull()
	config.LeadID = types.StringNull()
	config.StartDate = types.StringNull()
	config.DueDate = types.StringNull()
	config.Visibility = types.StringNull()
	config.DeletionProtection = types.BoolNull()
	config.WorkflowID = types.StringNull()

	//* When
	state := runUpdate(t, &projectResource{client: c}, &prior, &planned, &config).State

	//* Then
	if got := stateString(t, state, "title"); got != "new" {
		t.Errorf("title in state = %q, want the written title new", got)
	}
}
