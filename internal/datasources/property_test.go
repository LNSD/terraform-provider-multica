package datasources

import "testing"

func TestPropertyModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewPropertyDataSource()

	//* When
	diags := readNullStateInto(t, object, &propertyModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("propertyModel does not match the schema: %v", diags)
	}
}
