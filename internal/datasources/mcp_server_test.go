package datasources

import "testing"

func TestMcpServerModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewMCPServerDataSource()

	//* When
	diags := readNullStateInto(t, object, &mcpServerModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("mcpServerModel does not match the schema: %v", diags)
	}
}
