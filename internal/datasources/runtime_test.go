package datasources

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestRuntimeModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewRuntimeDataSource()

	//* When
	diags := readNullStateInto(t, object, &runtimeModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("runtimeModel does not match the schema: %v", diags)
	}
}

func TestRuntimeModel_WithNoOwnerID_ReadsNull(t *testing.T) {
	//* Given
	input := client.Runtime{}

	//* When
	got := newRuntimeModel(input)

	//* Then
	assertNull(t, "owner_id", got.OwnerID)
}
