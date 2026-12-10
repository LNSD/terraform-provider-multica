package datasources

import "testing"

func TestMemberModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceMemberDataSource()

	//* When
	diags := readNullStateInto(t, object, &memberModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("memberModel does not match the schema: %v", diags)
	}
}
