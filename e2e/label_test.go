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
	steps := []resource.TestStep{
		{
			Config: labelConfig("e2e-label", "#3b82f6"),
			Check:  testlib.CheckServerState("multica_label.test", cli.LabelGet, expectLabel("e2e-label", "#3b82f6")),
		},
		{
			Config:           labelConfig("e2e-label-renamed", "#ef4444"),
			ConfigPlanChecks: expectUpdateInPlace("multica_label.test"),
			Check:            testlib.CheckServerState("multica_label.test", cli.LabelGet, expectLabel("e2e-label-renamed", "#ef4444")),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
		CheckDestroy:             testlib.CheckDestroyed("multica_label", cli.LabelGet),
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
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
// configuration leaves unset, as a user would in the UI.
func editLabelInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		id, err := testlib.ResourceID(state, "multica_label.test")
		if err != nil {
			return err
		}
		return cli.LabelUpdate(context.Background(), id, "--description", "set in the UI")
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
	steps := []resource.TestStep{
		{
			Config: labelNameOnlyConfig("e2e-unmanaged-label"),
			Check:  editLabelInMultica(cli),
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:           labelNameOnlyConfig("e2e-unmanaged-label-renamed"),
			ConfigPlanChecks: expectUpdateInPlace("multica_label.test"),
			Check:            testlib.CheckServerState("multica_label.test", cli.LabelGet, expectLabelEditsKept),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
		CheckDestroy:             testlib.CheckDestroyed("multica_label", cli.LabelGet),
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
}
