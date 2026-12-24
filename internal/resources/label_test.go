package resources

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestLabelModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewLabelResource()

	//* When
	diags := readNullStateInto(t, object, &labelModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("labelModel does not match the schema: %v", diags)
	}
}

func TestLabelValidateConfig_WithNameAtLimit_ReturnsNoDiagnostics(t *testing.T) {
	//* Given
	config := labelModel{
		Name:  types.StringValue(strings.Repeat("é", 32)),
		Color: types.StringValue("#3b82f6"),
	}

	//* When
	diags := runValidateConfig(t, &labelResource{}, &config)

	//* Then
	if len(diags) != 0 {
		t.Errorf("ValidateConfig(name of 32 characters) = %v, want no diagnostics", diags)
	}
}

func TestLabelValidateConfig_WithNameOverLimit_ReturnsAttributeError(t *testing.T) {
	//* Given
	config := labelModel{
		Name:  types.StringValue(strings.Repeat("é", 33)),
		Color: types.StringValue("#3b82f6"),
	}

	//* When
	diags := runValidateConfig(t, &labelResource{}, &config)

	//* Then
	expectAttributeError(t, diags, "name", "The name is 33 characters long. Multica accepts 1 to 32.")
}

func TestLabelValidateConfig_WithUnknownName_ReturnsNoDiagnostics(t *testing.T) {
	//* Given
	config := labelModel{
		Name:  types.StringUnknown(),
		Color: types.StringValue("#3b82f6"),
	}

	//* When
	diags := runValidateConfig(t, &labelResource{}, &config)

	//* Then
	if len(diags) != 0 {
		t.Errorf("ValidateConfig(unknown name) = %v, want no diagnostics", diags)
	}
}

func TestLabelValidateConfig_WithEmptyName_ReturnsAttributeError(t *testing.T) {
	//* Given
	config := labelModel{
		Name:  types.StringValue(""),
		Color: types.StringValue("#3b82f6"),
	}

	//* When
	diags := runValidateConfig(t, &labelResource{}, &config)

	//* Then
	expectAttributeError(t, diags, "name", "The name is 0 characters long. Multica accepts 1 to 32.")
}
