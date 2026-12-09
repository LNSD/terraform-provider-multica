package datasources

import "testing"

func TestAgentsModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewAgentsDataSource()

	//* When
	diags := readNullStateInto(t, object, &agentsModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("agentsModel does not match the schema: %v", diags)
	}
}
