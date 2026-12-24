package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestProjectUpdate_RenameWithOptionalAttributesUnset_SendsOnlyTitleAndVisibility(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/projects/p1", http.StatusOK, client.Project{ID: "p1", Title: "new"})
	c := newClient(t, server.URL)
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
	expectWrite(t, server, http.MethodPut, "/api/projects/p1", "title", "visibility")
}

func TestProjectUpdate_MemberReadFails_StateHoldsWrittenTitle(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/projects/p1", http.StatusOK, client.Project{ID: "p1", Title: "new", Status: "planned", Priority: "none", Visibility: "workspace"})
	server.AnswerJSON("GET /api/projects/p1/members", http.StatusBadRequest, nil)
	c := newClient(t, server.URL)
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
	resp := runUpdate(t, &projectResource{client: c}, &prior, &planned, &config)
	state := resp.State

	//* Then
	if !resp.Diagnostics.HasError() {
		t.Error("Update reported no error, want the failed call reported")
	}
	if got := stateString(t, state, "title"); got != "new" {
		t.Errorf("title in state = %q, want the written title new", got)
	}
}

func TestProjectUpdate_RenameWithLeadAgentAndCheckinUnchanged_DoesNotSendThem(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/projects/p1", http.StatusOK, client.Project{ID: "p1", Title: "new"})
	c := newClient(t, server.URL)
	prior := projectModel{
		ID:                     types.StringValue("p1"),
		Title:                  types.StringValue("old"),
		Visibility:             types.StringValue("workspace"),
		MemberIDs:              types.SetValueMust(types.StringType, nil),
		WorkflowStatusMapping:  types.MapNull(types.StringType),
		LeadAgentID:            types.StringValue("a1"),
		CheckinEnabled:         types.BoolValue(true),
		CheckinIntervalSeconds: types.Int64Value(3600),
	}
	planned := prior
	planned.Title = types.StringValue("new")
	config := planned
	config.ID = types.StringNull()
	config.Visibility = types.StringNull()
	config.MemberIDs = types.SetNull(types.StringType)

	//* When
	runUpdate(t, &projectResource{client: c}, &prior, &planned, &config)

	//* Then
	// Sent unchanged, they would fail the rename for a token whose user does
	// not own the project's chat.
	expectWrite(t, server, http.MethodPut, "/api/projects/p1", "title", "visibility")
}
