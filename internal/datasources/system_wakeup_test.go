package datasources

import "testing"

func TestSystemWakeupModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSystemWakeupDataSource()

	//* When
	diags := readNullStateInto(t, object, &systemWakeupModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("systemWakeupModel does not match the schema: %v", diags)
	}
}
