// Package datasources implements the Multica Terraform data sources, one
// file per data source.
package datasources

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// providerClient returns the client the provider passed to a data source's
// Configure. It returns nil, with no error, before the provider itself is
// configured.
func providerClient(providerData any, diagnostics *diag.Diagnostics) *client.Client {
	if providerData == nil {
		return nil
	}
	multicaClient, ok := providerData.(*client.Client)
	if !ok {
		diagnostics.AddError(
			"Unexpected provider data",
			fmt.Sprintf("The data source expected a *client.Client and got %T. This is a bug in the provider; please report it.", providerData),
		)
		return nil
	}
	return multicaClient
}

// stringOrEmpty returns *value, or "" when value is nil.
func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// requireNonEmptyFilter reports an attribute error when a filter is set to
// "". Leaving the filter out is how a configuration asks for no filtering,
// so an empty value (often an unset variable) is a mistake that would
// otherwise silently match everything.
func requireNonEmptyFilter(value types.String, attribute string, diagnostics *diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() || value.ValueString() != "" {
		return
	}
	diagnostics.AddAttributeError(
		path.Root(attribute),
		"Empty "+attribute,
		"The "+attribute+" filter is set to an empty string. Set it to a provider such as claude, or leave it out to match every provider.",
	)
}
