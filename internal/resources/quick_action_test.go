package resources

import "testing"

func TestQuickActionModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewQuickActionResource()

	//* When
	diags := readNullStateInto(t, object, &quickActionModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("quickActionModel does not match the schema: %v", diags)
	}
}
