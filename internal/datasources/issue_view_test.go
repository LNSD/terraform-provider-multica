package datasources

import "testing"

func TestIssueViewModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewIssueViewDataSource()

	//* When
	diags := readNullStateInto(t, object, &issueViewModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("issueViewModel does not match the schema: %v", diags)
	}
}
