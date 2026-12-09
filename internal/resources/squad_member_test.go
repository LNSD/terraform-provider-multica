package resources

import "testing"

func TestSquadMemberResourceModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSquadMemberResource()

	//* When
	diags := readNullStateInto(t, object, &squadMemberResourceModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("squadMemberResourceModel does not match the schema: %v", diags)
	}
}
