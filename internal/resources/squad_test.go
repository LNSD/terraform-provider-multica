package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestSquadModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSquadResource()

	//* When
	diags := readNullStateInto(t, object, &squadModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("squadModel does not match the schema: %v", diags)
	}
}

func TestSquadCreate_InstructionsCallFails_StateHoldsCreatedSquad(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("POST /api/squads", http.StatusOK, client.Squad{ID: "s1", Name: "core", LeaderID: "a1", HandoffMode: "leader"})
	server.AnswerJSON("PUT /api/squads/s1", http.StatusBadRequest, nil)
	c := newClient(t, server.URL)
	memberType := squadMemberType
	planned := squadModel{
		ID:                 types.StringUnknown(),
		Name:               types.StringValue("core"),
		Description:        types.StringValue(""),
		Instructions:       types.StringValue("be brief"),
		HandoffMode:        types.StringUnknown(),
		LeaderID:           types.StringValue("a1"),
		AvatarURL:          types.StringNull(),
		Members:            types.SetUnknown(memberType),
		DeletionProtection: types.BoolValue(false),
	}
	config := planned
	config.ID = types.StringNull()
	config.Description = types.StringNull()
	config.HandoffMode = types.StringNull()
	config.Members = types.SetNull(memberType)
	config.DeletionProtection = types.BoolNull()

	//* When
	resp := runCreate(t, &squadResource{client: c}, &planned, &config)

	//* Then
	state := resp.State
	if !resp.Diagnostics.HasError() {
		t.Error("Create reported no error, want the failed call reported")
	}
	if got := stateString(t, state, "id"); got != "s1" {
		t.Errorf("id in state = %q, want the created squad s1", got)
	}
	if got := stateString(t, state, "handoff_mode"); got != "leader" {
		t.Errorf("handoff_mode in state = %q, want the server's leader", got)
	}
}
