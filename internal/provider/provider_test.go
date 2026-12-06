package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
)

func TestProviderSchemaIsValid(t *testing.T) {
	p := New("test")()

	resp := &provider.SchemaResponse{}
	p.Schema(t.Context(), provider.SchemaRequest{}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("schema has errors: %v", resp.Diagnostics)
	}
	diags := resp.Schema.ValidateImplementation(t.Context())
	if diags.HasError() {
		t.Fatalf("schema is invalid: %v", diags)
	}
	if !resp.Schema.Attributes["token"].IsSensitive() {
		t.Error("token must be sensitive")
	}
}
