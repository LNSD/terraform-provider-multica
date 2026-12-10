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
