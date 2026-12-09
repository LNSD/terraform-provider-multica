package datasources

import "testing"

func TestQuickActionModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewQuickActionDataSource()

	//* When
	diags := readNullStateInto(t, object, &quickActionModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("quickActionModel does not match the schema: %v", diags)
	}
}
