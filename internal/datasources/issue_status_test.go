package datasources

import "testing"

func TestIssueStatusModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewIssueStatusDataSource()

	//* When
	diags := readNullStateInto(t, object, &issueStatusModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("issueStatusModel does not match the schema: %v", diags)
	}
}
