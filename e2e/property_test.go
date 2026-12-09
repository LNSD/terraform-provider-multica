//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

// propertyNameOnlyConfig declares a property that sets only its name and
// type, so its description and icon are unmanaged.
func propertyNameOnlyConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_property" "test" {
  name = %q
  type = "text"
}
`, name)
}

// editPropertyInMultica changes, through the CLI, the attributes the
// configuration leaves unset, as a user would in the UI.
func editPropertyInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		id, err := testlib.ResourceID(state, "multica_property.test")
		if err != nil {
			return err
		}
		return cli.PropertyUpdate(context.Background(), id,
			"--description", "set in the UI",
			"--icon", "flag",
		)
	}
}

// expectPropertyEditsKept expects the server to keep what
// editPropertyInMultica set.
func expectPropertyEditsKept(property multicacli.Property) []testlib.Field {
	return []testlib.Field{
		{Name: "name", Got: property.Name, Want: "e2e-unmanaged-property-renamed"},
		{Name: "description", Got: testlib.Optional(property.Description), Want: "set in the UI"},
		{Name: "icon", Got: testlib.Optional(property.Icon), Want: "flag"},
	}
}

func TestProperty_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: propertyNameOnlyConfig("e2e-unmanaged-property"),
			Check:  editPropertyInMultica(cli),
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:           propertyNameOnlyConfig("e2e-unmanaged-property-renamed"),
			ConfigPlanChecks: expectUpdateInPlace("multica_property.test"),
			Check:            testlib.CheckServerState("multica_property.test", cli.PropertyGet, expectPropertyEditsKept),
		},
	}

	//* When
	// No CheckDestroy: Multica archives a property rather than deleting it.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
