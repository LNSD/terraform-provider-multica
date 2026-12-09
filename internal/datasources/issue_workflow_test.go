package datasources

import "testing"

func TestIssueWorkflowModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewIssueWorkflowDataSource()

	//* When
	diags := readNullStateInto(t, object, &issueWorkflowModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("issueWorkflowModel does not match the schema: %v", diags)
	}
}
