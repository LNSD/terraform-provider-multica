package datasources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAgentModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewAgentDataSource()

	//* When
	diags := readNullStateInto(t, object, &agentModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("agentModel does not match the schema: %v", diags)
	}
}

func TestAgentModel_WithNoDescription_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "description", got.Description)
}

func TestAgentModel_WithNoAvatarURL_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "avatar_url", got.AvatarURL)
}

func TestAgentModel_WithNoRuntimeID_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "runtime_id", got.RuntimeID)
}

func TestAgentModel_WithNoModel_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "model", got.Model)
}

func TestAgentModel_WithNoOwnerID_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "owner_id", got.OwnerID)
}

func TestAgentRead_WithOneMatch_ReadsIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents", http.StatusOK, []client.Agent{{ID: "a1", Name: "Reviewer"}, {ID: "a2", Name: "Builder"}})
	object := &agentDataSource{}
	req := configureLookup(t, object, server, map[string]string{"name": "Builder"})
	resp := datasource.ReadResponse{State: nullState(t, object)}

	//* When
	object.Read(t.Context(), req, &resp)

	//* Then
	if len(resp.Diagnostics) != 0 {
		t.Fatalf("Read() reported %v, want no diagnostics", resp.Diagnostics)
	}
	var id types.String
	if diags := resp.State.GetAttribute(t.Context(), path.Root("id"), &id); diags.HasError() {
		t.Fatalf("reading id from the state reported %v, want no error", diags)
	}
	if id.ValueString() != "a2" {
		t.Errorf("id = %s, want a2", id)
	}
}

func TestAgentRead_WithNoMatch_ReportsNotFound(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents", http.StatusOK, []client.Agent{{ID: "a1", Name: "Builder"}})
	object := &agentDataSource{}
	req := configureLookup(t, object, server, map[string]string{"name": "builder"})
	var resp datasource.ReadResponse

	//* When
	object.Read(t.Context(), req, &resp)

	//* Then
	assertLookupError(t, resp.Diagnostics,
		"No agent found",
		`No agent with name "builder" is in the configured workspace. Check the exact value in Multica. Archived agents are not listed.`,
	)
}

func TestAgentRead_WithSeveralMatches_ReportsThem(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/agents", http.StatusOK, []client.Agent{{ID: "a1", Name: "Builder"}, {ID: "a2", Name: "Builder"}})
	object := &agentDataSource{}
	req := configureLookup(t, object, server, map[string]string{"name": "Builder"})
	var resp datasource.ReadResponse

	//* When
	object.Read(t.Context(), req, &resp)

	//* Then
	assertLookupError(t, resp.Diagnostics,
		"Several agents found",
		`2 agents have name "Builder" in the configured workspace. Rename one of them in Multica so the lookup names exactly one.`,
	)
}
