package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func reposConfig(description string) string {
	return fmt.Sprintf(`
resource "multica_repos" "test" {
  repos = [
    { url = "https://example.com/tf-acc/one.git", description = %q },
    { url = "https://example.com/tf-acc/two.git" },
  ]
}
`, description)
}

// The test replaces the workspace's repository list, so run it only against
// a disposable workspace.
func TestAccRepos_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	steps := []resource.TestStep{
		{
			Config: reposConfig("first"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_repos.test", "id", os.Getenv("MULTICA_WORKSPACE")),
				resource.TestCheckResourceAttr("multica_repos.test", "repos.#", "2"),
				resource.TestCheckResourceAttr("multica_repos.test", "repos.1.description", ""),
			),
		},
		{
			Config: reposConfig("second"),
			Check:  resource.TestCheckResourceAttr("multica_repos.test", "repos.0.description", "second"),
		},
		{
			ResourceName:      "multica_repos.test",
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
