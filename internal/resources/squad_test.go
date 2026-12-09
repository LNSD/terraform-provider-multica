package resources

import "testing"

func TestSquadModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSquadResource()

	//* When
	diags := readNullStateInto(t, object, &squadModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("squadModel does not match the schema: %v", diags)
	}
}
