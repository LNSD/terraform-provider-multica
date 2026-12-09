package resources

import "testing"

func TestAutopilotModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewAutopilotResource()

	//* When
	diags := readNullStateInto(t, object, &autopilotModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("autopilotModel does not match the schema: %v", diags)
	}
}
