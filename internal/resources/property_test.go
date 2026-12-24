package resources

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestPropertyModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewPropertyResource()

	//* When
	diags := readNullStateInto(t, object, &propertyModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("propertyModel does not match the schema: %v", diags)
	}
}

func TestPropertyValidateConfig_WithNameAtLimit_ReturnsNoDiagnostics(t *testing.T) {
	//* Given
	config := propertyModel{
		Name:    types.StringValue(strings.Repeat("é", 32)),
		Type:    types.StringValue("text"),
		Options: types.ListNull(propertyOptionType),
	}

	//* When
	diags := runValidateConfig(t, &propertyResource{}, &config)

	//* Then
	if len(diags) != 0 {
		t.Errorf("ValidateConfig(name of 32 characters) = %v, want no diagnostics", diags)
	}
}

func TestPropertyValidateConfig_WithNameOverLimit_ReturnsAttributeError(t *testing.T) {
	//* Given
	config := propertyModel{
		Name:    types.StringValue(strings.Repeat("é", 33)),
		Type:    types.StringValue("text"),
		Options: types.ListNull(propertyOptionType),
	}

	//* When
	diags := runValidateConfig(t, &propertyResource{}, &config)

	//* Then
	expectAttributeError(t, diags, "name", "The name is 33 characters long. Multica accepts 1 to 32.")
}

func TestPropertyValidateConfig_WithDescriptionAtLimit_ReturnsNoDiagnostics(t *testing.T) {
	//* Given
	config := propertyModel{
		Name:        types.StringValue("Name"),
		Type:        types.StringValue("text"),
		Options:     types.ListNull(propertyOptionType),
		Description: types.StringValue(strings.Repeat("é", 500)),
	}

	//* When
	diags := runValidateConfig(t, &propertyResource{}, &config)

	//* Then
	if len(diags) != 0 {
		t.Errorf("ValidateConfig(description of 500 characters) = %v, want no diagnostics", diags)
	}
}

func TestPropertyValidateConfig_WithDescriptionOverLimit_ReturnsAttributeError(t *testing.T) {
	//* Given
	config := propertyModel{
		Name:        types.StringValue("Name"),
		Type:        types.StringValue("text"),
		Options:     types.ListNull(propertyOptionType),
		Description: types.StringValue(strings.Repeat("é", 501)),
	}

	//* When
	diags := runValidateConfig(t, &propertyResource{}, &config)

	//* Then
	expectAttributeError(t, diags, "description", `The description is 501 characters long. Multica accepts at most 500; set "" for none.`)
}

func TestPropertyValidateConfig_WithUnknownName_ReturnsNoDiagnostics(t *testing.T) {
	//* Given
	config := propertyModel{
		Name:    types.StringUnknown(),
		Type:    types.StringValue("text"),
		Options: types.ListNull(propertyOptionType),
	}

	//* When
	diags := runValidateConfig(t, &propertyResource{}, &config)

	//* Then
	if len(diags) != 0 {
		t.Errorf("ValidateConfig(unknown name) = %v, want no diagnostics", diags)
	}
}

func TestPropertyValidateConfig_WithEmptyName_ReturnsAttributeError(t *testing.T) {
	//* Given
	config := propertyModel{
		Name:    types.StringValue(""),
		Type:    types.StringValue("text"),
		Options: types.ListNull(propertyOptionType),
	}

	//* When
	diags := runValidateConfig(t, &propertyResource{}, &config)

	//* Then
	expectAttributeError(t, diags, "name", "The name is 0 characters long. Multica accepts 1 to 32.")
}
