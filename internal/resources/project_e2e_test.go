package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccProject_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	title := fmt.Sprintf("tf-acc-project-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title       = %q
  description = "terraform acceptance test"
  icon        = "🧪"
  status      = "in_progress"
  priority    = "high"
  start_date  = "2026-12-01"
  due_date    = "2027-01-31"
}
`, title),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_project.test", "id"),
				resource.TestCheckResourceAttr("multica_project.test", "status", "in_progress"),
				resource.TestCheckResourceAttr("multica_project.test", "due_date", "2027-01-31"),
			),
		},
		{
			// Removing the optional attributes clears them on the server.
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}
`, title+"-renamed"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_project.test", "title", title+"-renamed"),
				resource.TestCheckResourceAttr("multica_project.test", "status", "planned"),
				resource.TestCheckNoResourceAttr("multica_project.test", "description"),
				resource.TestCheckNoResourceAttr("multica_project.test", "due_date"),
			),
		},
		{
			ResourceName:      "multica_project.test",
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
