package resources

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// Each attribute backed by a client field marked //upstream:since tells the
// user, in its description, which Multica release it needs. Add a test when a
// new such attribute appears.

func TestAgentSchema_ToolDetailsVisibility_NamesItsRelease(t *testing.T) {
	//* Given
	want := "Requires Multica " + client.ToolDetailsVisibilitySince.Original() + " or later."

	//* When
	description := stringAttributeDescription(t, NewAgentResource(), "tool_details_visibility")

	//* Then
	if !strings.Contains(description, want) {
		t.Errorf("tool_details_visibility description = %q, want it to contain %q", description, want)
	}
}

func TestSquadSchema_HandoffMode_NamesItsRelease(t *testing.T) {
	//* Given
	want := "Requires Multica " + client.SquadHandoffModeSince.Original() + " or later."

	//* When
	description := stringAttributeDescription(t, NewSquadResource(), "handoff_mode")

	//* Then
	if !strings.Contains(description, want) {
		t.Errorf("handoff_mode description = %q, want it to contain %q", description, want)
	}
}

func TestProjectSchema_LeadAgentID_NamesItsRelease(t *testing.T) {
	//* Given
	want := "Requires Multica " + client.ProjectLeadAgentSince.Original() + " or later"

	//* When
	description := stringAttributeDescription(t, NewProjectResource(), "lead_agent_id")

	//* Then
	if !strings.Contains(description, want) {
		t.Errorf("lead_agent_id description = %q, want it to contain %q", description, want)
	}
}

func TestAutopilotSchema_ExecutionMode_NamesTheReleaseOfChatTurn(t *testing.T) {
	//* Given
	want := "`chat_turn` requires Multica " + client.ProjectLeadAgentSince.Original() + " or later"

	//* When
	description := stringAttributeDescription(t, NewAutopilotResource(), "execution_mode")

	//* Then
	if !strings.Contains(description, want) {
		t.Errorf("execution_mode description = %q, want it to contain %q", description, want)
	}
}

// stringAttributeDescription returns the description of the string attribute
// name in r's schema.
func stringAttributeDescription(t *testing.T, r resource.Resource, name string) string {
	t.Helper()
	var resp resource.SchemaResponse
	r.Schema(t.Context(), resource.SchemaRequest{}, &resp)
	attribute, ok := resp.Schema.Attributes[name].(schema.StringAttribute)
	if !ok {
		t.Fatalf("schema has no string attribute %s", name)
	}
	return attribute.Description
}
