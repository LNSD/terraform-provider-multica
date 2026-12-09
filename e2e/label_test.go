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

func labelConfig(name, color string) string {
	return fmt.Sprintf(`
resource "multica_label" "test" {
  resource_type = "agent"
  name          = %q
  description   = "e2e test"
  color         = %q
}
`, name, color)
}

// expectLabel lists the label fields labelConfig sets.
func expectLabel(name, color string) func(multicacli.Label) []testlib.Field {
	return func(label multicacli.Label) []testlib.Field {
		return []testlib.Field{
			{Name: "name", Got: label.Name, Want: name},
			{Name: "color", Got: label.Color, Want: color},
			{Name: "description", Got: label.Description, Want: "e2e test"},
			{Name: "resource_type", Got: label.ResourceType, Want: "agent"},
		}
	}
}

func TestLabel_CreateUpdateDestroy_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	final := multicatest.NewState("updated")
	updating := multicatest.NewPlan("updating")
	created := testlib.NewSnapshot[multicacli.Label]("created")
	updated := testlib.NewSnapshot[multicacli.Label]("updated")
	steps := []resource.TestStep{
		{
			Config:            labelConfig("e2e-label", "#3b82f6"),
			ConfigStateChecks: []statecheck.StateCheck{created.Record("multica_label.test", cli.LabelGet)},
		},
		{
			Config:            labelConfig("e2e-label-renamed", "#ef4444"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record("multica_label.test", cli.LabelGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t, expectLabel("e2e-label", "#3b82f6"))
	updating.Check(t, expectUpdateInPlace("multica_label.test")...)
	updated.Check(t, expectLabel("e2e-label-renamed", "#ef4444"))
	testlib.AssertDestroyed(t, final, "multica_label", cli.LabelGet)
}

// labelNameOnlyConfig declares a label that sets only its name and color,
// so its description is unmanaged.
func labelNameOnlyConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_label" "test" {
  name  = %q
  color = "#3b82f6"
}
`, name)
}

// editLabelInMultica changes, through the CLI, the description the
// configuration leaves unset on the label *id, as a user would in the UI.
func editLabelInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		if err := cli.LabelUpdate(t.Context(), *id, "--description", "set in the UI"); err != nil {
			t.Fatalf("editing the label in Multica: %v", err)
		}
	}
}

// expectLabelEditsKept expects the server to keep what editLabelInMultica
// set.
func expectLabelEditsKept(label multicacli.Label) []testlib.Field {
	return []testlib.Field{
		{Name: "name", Got: label.Name, Want: "e2e-unmanaged-label-renamed"},
		{Name: "description", Got: label.Description, Want: "set in the UI"},
	}
}

func TestLabel_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var id string
	final := multicatest.NewState("renamed")
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.Label]("renamed")
	steps := []resource.TestStep{
		{
			Config:            labelNameOnlyConfig("e2e-unmanaged-label"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_label.test", &id)},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:         editLabelInMultica(t, cli, &id),
			Config:            labelNameOnlyConfig("e2e-unmanaged-label-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_label.test", cli.LabelGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	renaming.Check(t, expectUpdateInPlace("multica_label.test")...)
	renamed.Check(t, expectLabelEditsKept)
	testlib.AssertDestroyed(t, final, "multica_label", cli.LabelGet)
}
