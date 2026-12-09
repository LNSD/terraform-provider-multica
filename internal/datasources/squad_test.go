package datasources

import "testing"

func TestSquadModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSquadDataSource()

	//* When
	diags := readNullStateInto(t, object, &squadModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("squadModel does not match the schema: %v", diags)
	}
}
