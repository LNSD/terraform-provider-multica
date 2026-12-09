package resources

import "testing"

func TestDocModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewDocResource()

	//* When
	diags := readNullStateInto(t, object, &docModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("docModel does not match the schema: %v", diags)
	}
}
