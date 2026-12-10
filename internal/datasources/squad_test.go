package datasources

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestSquadModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSquadDataSource()

	//* When
	diags := readNullStateInto(t, object, &squadModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("squadModel does not match the schema: %v", diags)
	}
}

func TestSquadModel_WithNoDescription_ReadsNull(t *testing.T) {
	//* Given
	input := client.Squad{}

	//* When
	got := newSquadModel(input)

	//* Then
	assertNull(t, "description", got.Description)
}
