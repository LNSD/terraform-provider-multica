package resources

import "testing"

func TestRuntimeProfileModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewRuntimeProfileResource()

	//* When
	diags := readNullStateInto(t, object, &runtimeProfileModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("runtimeProfileModel does not match the schema: %v", diags)
	}
}
