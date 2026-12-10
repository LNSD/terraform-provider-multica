package datasources

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestWorkspaceModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewWorkspaceDataSource()

	//* When
	diags := readNullStateInto(t, object, &workspaceModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("workspaceModel does not match the schema: %v", diags)
	}
}

func TestWorkspaceModel_WithNoDescription_ReadsNull(t *testing.T) {
	//* Given
	input := &client.Workspace{}

	//* When
	got := newWorkspaceModel(input)

	//* Then
	assertNull(t, "description", got.Description)
}

func TestWorkspaceModel_WithNoContext_ReadsNull(t *testing.T) {
	//* Given
	input := &client.Workspace{}

	//* When
	got := newWorkspaceModel(input)

	//* Then
	assertNull(t, "context", got.Context)
}
