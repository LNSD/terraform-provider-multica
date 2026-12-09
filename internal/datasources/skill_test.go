package datasources

import "testing"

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
