package resources

import "testing"

func TestAgentMCPServerModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewAgentMCPServerResource()

	//* When
	diags := readNullStateInto(t, object, &agentMCPServerModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("agentMCPServerModel does not match the schema: %v", diags)
	}
}
