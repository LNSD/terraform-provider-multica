package datasources

import "testing"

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
