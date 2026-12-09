package resources

import "testing"

func TestProjectResourceModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewProjectResourceResource()

	//* When
	diags := readNullStateInto(t, object, &projectResourceModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("projectResourceModel does not match the schema: %v", diags)
	}
}
