package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestQuickActionModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewQuickActionResource()

	//* When
	diags := readNullStateInto(t, object, &quickActionModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("quickActionModel does not match the schema: %v", diags)
	}
}

func TestQuickActionCreate_StatusCallFails_StateHoldsCreatedAction(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("POST /api/quick-actions", http.StatusCreated, client.QuickAction{
		ID: "qa1", Name: "triage", AssigneeType: "agent", AssigneeID: "a1", Prompt: "Triage it.", Visibility: "public", Status: "active",
	})
	server.AnswerJSON("PATCH /api/quick-actions/qa1", http.StatusBadRequest, nil)
	c := newClient(t, server.URL)
	planned := quickActionModel{
		ID:           types.StringUnknown(),
		Name:         types.StringValue("triage"),
		Description:  types.StringUnknown(),
		Prompt:       types.StringValue("Triage it."),
		AssigneeType: types.StringValue("agent"),
		AssigneeID:   types.StringValue("a1"),
		Visibility:   types.StringUnknown(),
		Status:       types.StringValue("archived"),
	}
	config := planned
	config.ID = types.StringNull()
	config.Description = types.StringNull()
	config.Visibility = types.StringNull()

	//* When
	resp := runCreate(t, &quickActionResource{client: c}, &planned, &config)

	//* Then
	if errs := resp.Diagnostics.Errors(); len(errs) != 1 || errs[0].Summary() != "Unable to set quick action status" {
		t.Errorf("errors = %v, want only the failed status call", errs)
	}
	if got := stateString(t, resp.State, "id"); got != "qa1" {
		t.Errorf("id in state = %q, want the created action qa1", got)
	}
	if got := stateString(t, resp.State, "status"); got != "active" {
		t.Errorf("status in state = %q, want the server's active", got)
	}
}
