//go:build e2e

package e2e

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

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
			Config: labelConfig("e2e-label-renamed", "#ef4444"),
			// An update in place, not a replacement, so the provider's
			// Update is what changed the server.
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_label.test", plancheck.ResourceActionUpdate),
				},
			},
			Check: testlib.CheckServerState("multica_label.test", cli.LabelGet, expectLabel("e2e-label-renamed", "#ef4444")),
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
