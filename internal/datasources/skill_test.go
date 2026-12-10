package datasources

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestSkillModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSkillDataSource()

	//* When
	diags := readNullStateInto(t, object, &skillModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("skillModel does not match the schema: %v", diags)
	}
}

func TestSkillModel_WithNoDescription_ReadsNull(t *testing.T) {
	//* Given
	input := client.Skill{}

	//* When
	got := newSkillModel(input)

	//* Then
	assertNull(t, "description", got.Description)
}
