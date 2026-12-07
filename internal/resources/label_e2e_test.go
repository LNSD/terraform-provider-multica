package resources_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func labelConfig(name, color string) string {
	return fmt.Sprintf(`
resource "multica_label" "test" {
  resource_type = "agent"
  name          = %q
  description   = "terraform acceptance test"
  color         = %q
}
`, name, color)
}

func TestAccLabel_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	name := fmt.Sprintf("tf-acc-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: labelConfig(name, "#3b82f6"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("resource_type"), knownvalue.StringExact("agent")),
				statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("color"), knownvalue.StringExact("#3b82f6")),
			},
		},
		{
			Config: labelConfig(name+"-2", "#ef4444"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-2")),
				statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("color"), knownvalue.StringExact("#ef4444")),
			},
		},
		{
			ResourceName:      "multica_label.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_label.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_label", getLabel),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// getLabel is the lookup checkDestroyed runs for multica_label.
func getLabel(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Labels.Get(ctx, client.LabelID(id))
	return err
}
