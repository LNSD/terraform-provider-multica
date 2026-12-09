package resources

import "testing"

func TestAutopilotTriggerModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewAutopilotTriggerResource()

	//* When
	diags := readNullStateInto(t, object, &autopilotTriggerModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("autopilotTriggerModel does not match the schema: %v", diags)
	}
}
