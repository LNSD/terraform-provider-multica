package resources

import "testing"

func TestWorkspaceAvatarModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceAvatarResource()

	//* When
	diags := readNullStateInto(t, object, &workspaceAvatarModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("workspaceAvatarModel does not match the schema: %v", diags)
	}
}
