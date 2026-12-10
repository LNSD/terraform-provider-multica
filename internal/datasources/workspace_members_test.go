package datasources

import "testing"

func TestMembersModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceMembersDataSource()

	//* When
	diags := readNullStateInto(t, object, &membersModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("membersModel does not match the schema: %v", diags)
	}
}
