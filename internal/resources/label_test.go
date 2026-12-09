package resources

import "testing"

func TestLabelModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewLabelResource()

	//* When
	diags := readNullStateInto(t, object, &labelModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("labelModel does not match the schema: %v", diags)
	}
}
