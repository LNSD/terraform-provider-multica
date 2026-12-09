package datasources

import "testing"

func TestSkillsModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSkillsDataSource()

	//* When
	diags := readNullStateInto(t, object, &skillsModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("skillsModel does not match the schema: %v", diags)
	}
}
