package resources

import "testing"

func TestIssueViewModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewIssueViewResource()

	//* When
	diags := readNullStateInto(t, object, &issueViewModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("issueViewModel does not match the schema: %v", diags)
	}
}
