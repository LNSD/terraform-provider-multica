package datasources

import "testing"

func TestWorkspaceModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceDataSource()

	//* When
	diags := readNullStateInto(t, object, &workspaceModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("workspaceModel does not match the schema: %v", diags)
	}
}
