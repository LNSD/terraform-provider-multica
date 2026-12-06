package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_label.test", "id"),
				resource.TestCheckResourceAttr("multica_label.test", "resource_type", "agent"),
				resource.TestCheckResourceAttr("multica_label.test", "color", "#3b82f6"),
			),
		},
		{
			Config: labelConfig(name+"-2", "#ef4444"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_label.test", "name", name+"-2"),
				resource.TestCheckResourceAttr("multica_label.test", "color", "#ef4444"),
			),
		},
		{
			ResourceName:      "multica_label.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
