package datasources_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccProject_LookupByTitle_FindsTheProject(t *testing.T) {
	//* Given
	config := fmt.Sprintf(`
resource "multica_project" "test" {
  title  = %q
  status = "in_progress"
}

data "multica_project" "test" {
  title      = multica_project.test.title
  depends_on = [multica_project.test]
}
`, testName("project"))

	checks := []statecheck.StateCheck{
		sameID("data.multica_project.test", "multica_project.test"),
		statecheck.ExpectKnownValue("data.multica_project.test", tfjsonpath.New("status"), knownvalue.StringExact("in_progress")),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}

func TestAccProject_TitleSharedByTwo_Fails(t *testing.T) {
	//* Given
	// Project titles need not be unique, so the lookup cannot pick one.
	config := fmt.Sprintf(`
resource "multica_project" "one" {
  title = %[1]q
}

resource "multica_project" "two" {
  title = %[1]q
}

data "multica_project" "test" {
  title      = %[1]q
  depends_on = [multica_project.one, multica_project.two]
}
`, testName("project-twice"))

	steps := []resource.TestStep{
		{Config: config, ExpectError: regexp.MustCompile("Several projects found")},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the project resource's own test proves its destroy.
		ProtoV6ProviderFactories: providerFactories(),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the plan failed with that error.
}

func TestAccProject_UnknownTitle_Fails(t *testing.T) {
	//* Given
	config := `
data "multica_project" "test" {
  title = "no project has this title"
}
`

	steps := []resource.TestStep{
		{Config: config, ExpectError: regexp.MustCompile("No project found")},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: a data source creates nothing.
		ProtoV6ProviderFactories: providerFactories(),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the plan failed with that error.
}
