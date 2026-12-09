package resources

import "testing"

func TestDocFolderModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewDocFolderResource()

	//* When
	diags := readNullStateInto(t, object, &docFolderModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("docFolderModel does not match the schema: %v", diags)
	}
}
