package resources

import "testing"

func TestWorkspaceMemberModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceMemberResource()

	//* When
	diags := readNullStateInto(t, object, &workspaceMemberModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("workspaceMemberModel does not match the schema: %v", diags)
	}
}
