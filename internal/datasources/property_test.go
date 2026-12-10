package datasources

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestPropertyModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewPropertyDataSource()

	//* When
	diags := readNullStateInto(t, object, &propertyModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("propertyModel does not match the schema: %v", diags)
	}
}

func TestPropertyModel_WithNoDescription_ReadsNull(t *testing.T) {
	//* Given
	input := client.Property{}

	//* When
	got := newPropertyModel(input)

	//* Then
	assertNull(t, "description", got.Description)
}
