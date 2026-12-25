package datasources_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccProject_LookupByTitle_FindsTheProject(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := fmt.Sprintf(`
resource "multica_project" "test" {
  title  = %q
  status = "in_progress"
}

data "multica_project" "test" {
  title      = multica_project.test.title
  depends_on = [multica_project.test]
}
`, multicatest.Name("project"))

	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: each resource's own test proves its destroy;
	// this test is about the lookup.
	applied.Check(t,
		sameID("data.multica_project.test", "multica_project.test"),
		statecheck.ExpectKnownValue("data.multica_project.test", tfjsonpath.New("status"), knownvalue.StringExact("in_progress")),
	)
}

func TestAccProject_TitleSharedByTwo_FailsPlan(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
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
`, multicatest.Name("project-twice"))

	var failed multicatest.Errors
	steps := []resource.TestStep{
		{Config: config},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ErrorCheck:               failed.Record,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the project resource's own test proves its destroy.
	failed.Match(t, regexp.MustCompile("Several projects found"))
}

func TestAccProject_UnknownTitle_FailsPlan(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := `
data "multica_project" "test" {
  title = "no project has this title"
}
`

	var failed multicatest.Errors
	steps := []resource.TestStep{
		{Config: config},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ErrorCheck:               failed.Record,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: a data source creates nothing.
	failed.Match(t, regexp.MustCompile("No project found"))
}
