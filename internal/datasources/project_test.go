package datasources

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestProjectModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewProjectDataSource()

	//* When
	diags := readNullStateInto(t, object, &projectModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("projectModel does not match the schema: %v", diags)
	}
}

func TestProjectModel_WithNoDescription_ReadsNull(t *testing.T) {
	//* Given
	input := client.Project{}

	//* When
	got := newProjectModel(input)

	//* Then
	assertNull(t, "description", got.Description)
}

func TestProjectModel_WithNoLeadType_ReadsNull(t *testing.T) {
	//* Given
	input := client.Project{}

	//* When
	got := newProjectModel(input)

	//* Then
	assertNull(t, "lead_type", got.LeadType)
}

func TestProjectModel_WithNoLeadID_ReadsNull(t *testing.T) {
	//* Given
	input := client.Project{}

	//* When
	got := newProjectModel(input)

	//* Then
	assertNull(t, "lead_id", got.LeadID)
}

func TestProjectModel_WithLeadAgentAndCheckin_ReadsThem(t *testing.T) {
	//* Given
	lead, enabled, interval := client.AgentID("a1"), true, int64(3600)
	input := client.Project{LeadAgentID: &lead, CheckinEnabled: &enabled, CheckinIntervalSeconds: &interval}

	//* When
	got := newProjectModel(input)

	//* Then
	if got.LeadAgentID.ValueString() != "a1" {
		t.Errorf("lead_agent_id = %s, want a1", got.LeadAgentID)
	}
	if !got.CheckinEnabled.ValueBool() {
		t.Errorf("checkin_enabled = %s, want true", got.CheckinEnabled)
	}
	if got.CheckinIntervalSeconds.ValueInt64() != 3600 {
		t.Errorf("checkin_interval_seconds = %s, want 3600", got.CheckinIntervalSeconds)
	}
}
