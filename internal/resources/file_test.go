package resources

import "testing"

func TestFileModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewFileResource()

	//* When
	diags := readNullStateInto(t, object, &fileModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("fileModel does not match the schema: %v", diags)
	}
}
