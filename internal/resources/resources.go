// Package resources implements the Multica Terraform resources, one file per
// resource.
package resources

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// hexColorPattern is the form the server stores a color in. The server also
// accepts upper case and a missing "#", but returns the normalised form, so
// any other spelling would show a change on every plan.
var hexColorPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// providerClient returns the client the provider passed to a resource's
// Configure. It returns nil, with no error, before the provider itself is
// configured.
func providerClient(providerData any, diags *diag.Diagnostics) *client.Client {
	if providerData == nil {
		return nil
	}
	multicaClient, ok := providerData.(*client.Client)
	if !ok {
		diags.AddError(
			"Unexpected provider data",
			fmt.Sprintf("The resource expected a *client.Client and got %T. This is a bug in the provider; please report it.", providerData),
		)
		return nil
	}
	return multicaClient
}

// hasSurroundingSpace reports whether value starts or ends with whitespace.
// The server trims such values, so the state would never match the
// configuration.
func hasSurroundingSpace(value string) bool {
	return strings.TrimSpace(value) != value
}

// isKnown reports whether a value is set: neither null nor unknown.
func isKnown(value attr.Value) bool {
	return !value.IsNull() && !value.IsUnknown()
}
