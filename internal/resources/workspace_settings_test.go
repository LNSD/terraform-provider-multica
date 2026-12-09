package resources

import "testing"

func TestWorkspaceSettingsModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceSettingsResource()

	//* When
	diags := readNullStateInto(t, object, &workspaceSettingsModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("workspaceSettingsModel does not match the schema: %v", diags)
	}
}
