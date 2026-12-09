//go:build e2e

package e2e

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
// configuration leaves unset on the object *id, as a user would in the UI.
func editPropertyInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		if err := cli.PropertyUpdate(t.Context(), *id,
			"--description", "set in the UI",
			"--icon", "flag",
		); err != nil {
			t.Fatalf("editing multica_property.test in Multica: %v", err)
		}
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
	var id string
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.Property]("renamed")
	steps := []resource.TestStep{
		{
			Config:            propertyNameOnlyConfig("e2e-unmanaged-property"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_property.test", &id)},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:         editPropertyInMultica(t, cli, &id),
			Config:            propertyNameOnlyConfig("e2e-unmanaged-property-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_property.test", cli.PropertyGet)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	renaming.Check(t, expectUpdateInPlace("multica_property.test")...)
	renamed.Check(t, expectPropertyEditsKept)
	// No destroy assertion: Multica archives a property rather than deleting it.
}
