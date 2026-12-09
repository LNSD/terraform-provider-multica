package datasources

import "testing"

func TestAgentModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewAgentDataSource()

	//* When
	diags := readNullStateInto(t, object, &agentModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("agentModel does not match the schema: %v", diags)
	}
}
