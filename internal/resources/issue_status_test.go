package resources

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestIssueStatusModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewIssueStatusResource()

	//* When
	diags := readNullStateInto(t, object, &issueStatusModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("issueStatusModel does not match the schema: %v", diags)
	}
}

func TestIssueStatusValidateConfig_WithNameAtLimit_ReturnsNoDiagnostics(t *testing.T) {
	//* Given
	config := issueStatusModel{
		Name:     types.StringValue(strings.Repeat("é", 64)),
		Category: types.StringValue("started"),
	}

	//* When
	diags := runValidateConfig(t, &issueStatusResource{}, &config)

	//* Then
	if len(diags) != 0 {
		t.Errorf("ValidateConfig(name of 64 characters) = %v, want no diagnostics", diags)
	}
}

func TestIssueStatusValidateConfig_WithNameOverLimit_ReturnsAttributeError(t *testing.T) {
	//* Given
	config := issueStatusModel{
		Name:     types.StringValue(strings.Repeat("é", 65)),
		Category: types.StringValue("started"),
	}

	//* When
	diags := runValidateConfig(t, &issueStatusResource{}, &config)

	//* Then
	expectAttributeError(t, diags, "name", "The name is 65 characters long. Multica accepts 1 to 64.")
}

func TestIssueStatusValidateConfig_WithDescriptionAtLimit_ReturnsNoDiagnostics(t *testing.T) {
	//* Given
	config := issueStatusModel{
		Name:        types.StringValue("Name"),
		Category:    types.StringValue("started"),
		Description: types.StringValue(strings.Repeat("é", 256)),
	}

	//* When
	diags := runValidateConfig(t, &issueStatusResource{}, &config)

	//* Then
	if len(diags) != 0 {
		t.Errorf("ValidateConfig(description of 256 characters) = %v, want no diagnostics", diags)
	}
}

func TestIssueStatusValidateConfig_WithDescriptionOverLimit_ReturnsAttributeError(t *testing.T) {
	//* Given
	config := issueStatusModel{
		Name:        types.StringValue("Name"),
		Category:    types.StringValue("started"),
		Description: types.StringValue(strings.Repeat("é", 257)),
	}

	//* When
	diags := runValidateConfig(t, &issueStatusResource{}, &config)

	//* Then
	expectAttributeError(t, diags, "description", "The description is 257 characters long. Multica accepts at most 256.")
}
