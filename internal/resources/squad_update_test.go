package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestSquadUpdate_RenameWithOptionalAttributesUnset_SendsOnlyName(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/squads/s1", http.StatusOK, client.Squad{ID: "s1", Name: "new"})
	c := newClient(t, server.URL)
	prior := squadModel{
		ID:                 types.StringValue("s1"),
		Name:               types.StringValue("old"),
		Description:        types.StringValue("set in the UI"),
		Instructions:       types.StringValue("set in the UI"),
		HandoffMode:        types.StringValue("direct"),
		LeaderID:           types.StringValue("a1"),
		AvatarURL:          types.StringNull(),
		Members:            types.SetValueMust(types.ObjectType{AttrTypes: squadMemberAttrTypes}, nil),
		DeletionProtection: types.BoolValue(false),
	}
	planned := prior
	planned.Name = types.StringValue("new")
	config := planned
	config.ID = types.StringNull()
	config.Description = types.StringNull()
	config.Instructions = types.StringNull()
	config.HandoffMode = types.StringNull()
	config.Members = types.SetNull(types.ObjectType{AttrTypes: squadMemberAttrTypes})
	config.DeletionProtection = types.BoolNull()

	//* When
	runUpdate(t, &squadResource{client: c}, &prior, &planned, &config)

	//* Then
	expectWrite(t, server, http.MethodPut, "/api/squads/s1", "name")
}

func TestSquadCreate_InstructionsCallFails_StateHoldsCreatedSquad(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("POST /api/squads", http.StatusOK, client.Squad{ID: "s1", Name: "core", LeaderID: "a1", HandoffMode: "leader"})
	server.AnswerJSON("PUT /api/squads/s1", http.StatusBadRequest, nil)
	c := newClient(t, server.URL)
	memberType := types.ObjectType{AttrTypes: squadMemberAttrTypes}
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
	state := resp.State

	//* Then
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

func TestSquadUpdate_MemberCallFails_StateHoldsUpdatedSquad(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/squads/s1", http.StatusOK, client.Squad{ID: "s1", Name: "new", LeaderID: "a1", HandoffMode: "leader"})
	server.AnswerJSON("GET /api/squads/s1/members", http.StatusBadRequest, nil)
	c := newClient(t, server.URL)
	memberType := types.ObjectType{AttrTypes: squadMemberAttrTypes}
	prior := squadModel{
		ID:                 types.StringValue("s1"),
		Name:               types.StringValue("old"),
		Description:        types.StringValue(""),
		Instructions:       types.StringValue(""),
		HandoffMode:        types.StringValue("leader"),
		LeaderID:           types.StringValue("a1"),
		AvatarURL:          types.StringNull(),
		Members:            types.SetValueMust(memberType, nil),
		DeletionProtection: types.BoolValue(false),
	}
	planned := prior
	planned.Name = types.StringValue("new")
	planned.Members = types.SetValueMust(memberType, []attr.Value{
		types.ObjectValueMust(squadMemberAttrTypes, map[string]attr.Value{
			"type": types.StringValue("agent"),
			"id":   types.StringValue("a2"),
			"role": types.StringValue(""),
		}),
	})
	config := planned
	config.ID = types.StringNull()
	config.Description = types.StringNull()
	config.Instructions = types.StringNull()
	config.HandoffMode = types.StringNull()
	config.DeletionProtection = types.BoolNull()

	//* When
	resp := runUpdate(t, &squadResource{client: c}, &prior, &planned, &config)
	state := resp.State

	//* Then
	if !resp.Diagnostics.HasError() {
		t.Error("Update reported no error, want the failed call reported")
	}
	if got := stateString(t, state, "name"); got != "new" {
		t.Errorf("name in state = %q, want the written name new", got)
	}
}
