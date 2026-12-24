package resources

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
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

func TestSquadUpdate_MemberAddRefused_ReportsMemberSquadAndReason(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/squads/s1", http.StatusOK, client.Squad{ID: "s1", Name: "core", LeaderID: "a1", HandoffMode: "leader"})
	server.AnswerJSON("GET /api/squads/s1/members", http.StatusOK, []client.SquadMember{})
	server.AnswerJSON("POST /api/squads/s1/members", http.StatusBadRequest, map[string]string{"error": "agent is archived"})
	c := newClient(t, server.URL)
	prior := squadWithMembers()
	planned := squadWithMembers(squadAgentMember("a2", ""))

	//* When
	resp := runUpdate(t, &squadResource{client: c}, &prior, &planned, &planned)

	//* Then
	expectSquadMemberError(t, resp.Diagnostics, "Unable to add squad member", `Adding agent "a2" to squad "s1"`, "agent is archived")
}

func TestSquadUpdate_MemberRoleChangeRefused_ReportsMemberSquadAndReason(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/squads/s1", http.StatusOK, client.Squad{ID: "s1", Name: "core", LeaderID: "a1", HandoffMode: "leader"})
	server.AnswerJSON("GET /api/squads/s1/members", http.StatusOK, []client.SquadMember{
		{SquadMemberKey: client.SquadMemberKey{MemberType: client.SquadMemberAgent, MemberID: "a2"}},
	})
	server.AnswerJSON("PATCH /api/squads/s1/members/role", http.StatusBadRequest, map[string]string{"error": "role is too long"})
	c := newClient(t, server.URL)
	prior := squadWithMembers(squadAgentMember("a2", ""))
	planned := squadWithMembers(squadAgentMember("a2", "critic"))

	//* When
	resp := runUpdate(t, &squadResource{client: c}, &prior, &planned, &planned)

	//* Then
	expectSquadMemberError(t, resp.Diagnostics, "Unable to set squad member role", `Setting the role of agent "a2" in squad "s1"`, "role is too long")
}

// squadWithMembers is the model of the squad s1, led by a1, with members.
func squadWithMembers(members ...attr.Value) squadModel {
	return squadModel{
		ID:                 types.StringValue("s1"),
		Name:               types.StringValue("core"),
		Description:        types.StringValue(""),
		Instructions:       types.StringValue(""),
		HandoffMode:        types.StringValue("leader"),
		LeaderID:           types.StringValue("a1"),
		AvatarURL:          types.StringNull(),
		Members:            types.SetValueMust(types.ObjectType{AttrTypes: squadMemberAttrTypes}, members),
		DeletionProtection: types.BoolValue(false),
	}
}

// squadAgentMember is the members element of the agent id with role.
func squadAgentMember(id, role string) attr.Value {
	return types.ObjectValueMust(squadMemberAttrTypes, map[string]attr.Value{
		"type": types.StringValue("agent"),
		"id":   types.StringValue(id),
		"role": types.StringValue(role),
	})
}

// expectSquadMemberError fails t unless diags is one error with summary whose
// detail says what the provider was doing and the server's reason.
func expectSquadMemberError(t *testing.T, diags diag.Diagnostics, summary, doing, reason string) {
	t.Helper()
	if len(diags) != 1 || diags.ErrorsCount() != 1 {
		t.Fatalf("diagnostics = %v, want one error", diags)
	}
	if got := diags[0].Summary(); got != summary {
		t.Errorf("error summary = %q, want %q", got, summary)
	}
	detail := diags[0].Detail()
	if !strings.Contains(detail, doing) {
		t.Errorf("error detail = %q, want it to contain %q", detail, doing)
	}
	if !strings.Contains(detail, reason) {
		t.Errorf("error detail = %q, want it to contain the server's reason %q", detail, reason)
	}
}
