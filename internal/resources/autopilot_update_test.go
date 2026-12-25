package resources

import (
	"net/http"
	"strings"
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

func TestAutopilotUpdate_ProjectChangedWithChatTurnSetInMultica_SendsNullTargetChat(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PATCH /api/autopilots/ap1", http.StatusOK, client.Autopilot{ID: "ap1", Title: "nightly", ExecutionMode: client.AutopilotChatTurn})
	c := newClient(t, server.URL)
	prior := autopilotModel{
		ID:            types.StringValue("ap1"),
		Title:         types.StringValue("nightly"),
		ProjectID:     types.StringValue("p1"),
		AssigneeType:  types.StringValue("agent"),
		AssigneeID:    types.StringValue("a1"),
		ExecutionMode: types.StringValue("chat_turn"),
	}
	planned := prior
	planned.ProjectID = types.StringValue("p2")
	config := planned
	config.ID = types.StringNull()
	config.ExecutionMode = types.StringNull()

	//* When
	runUpdate(t, &autopilotResource{client: c}, &prior, &planned, &config)

	//* Then
	// Omitted, the server would keep the chat of p1 and refuse the move.
	expectWrite(t, server, http.MethodPatch, "/api/autopilots/ap1", "title", "assignee_type", "assignee_id", "project_id", "target_chat_session_id")
	for _, request := range server.Requests() {
		if request.Method == http.MethodPatch && !strings.Contains(string(request.Body), `"target_chat_session_id":null`) {
			t.Errorf("PATCH body = %s, want target_chat_session_id null", request.Body)
		}
	}
}
