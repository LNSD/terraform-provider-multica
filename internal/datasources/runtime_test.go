package datasources

import "testing"

func TestRuntimeModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewRuntimeDataSource()

	//* When
	diags := readNullStateInto(t, object, &runtimeModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("runtimeModel does not match the schema: %v", diags)
	}
}
