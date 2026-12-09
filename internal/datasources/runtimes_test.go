package datasources

import "testing"

func TestRuntimesModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewRuntimesDataSource()

	//* When
	diags := readNullStateInto(t, object, &runtimesModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("runtimesModel does not match the schema: %v", diags)
	}
}
