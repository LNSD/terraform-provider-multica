//go:build e2e

package e2e

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

const projectFullConfig = `
resource "multica_project" "test" {
  title       = "e2e-project"
  description = "e2e test"
  status      = "in_progress"
  priority    = "high"
  due_date    = "2027-01-31"
}
`

// projectMinimalConfig drops the optional attributes, which clears them on
// the server.
const projectMinimalConfig = `
resource "multica_project" "test" {
  title = "e2e-project-renamed"
}
`

func expectFullProject(project multicacli.Project) []testlib.Field {
	return []testlib.Field{
		{Name: "title", Got: project.Title, Want: "e2e-project"},
		{Name: "description", Got: testlib.Optional(project.Description), Want: "e2e test"},
		{Name: "status", Got: project.Status, Want: "in_progress"},
		{Name: "priority", Got: project.Priority, Want: "high"},
		{Name: "due_date", Got: testlib.Optional(project.DueDate), Want: "2027-01-31"},
	}
}

func expectMinimalProject(project multicacli.Project) []testlib.Field {
	return []testlib.Field{
		{Name: "title", Got: project.Title, Want: "e2e-project-renamed"},
		{Name: "description", Got: testlib.Optional(project.Description), Want: ""},
		{Name: "due_date", Got: testlib.NullOr(project.DueDate), Want: testlib.Null},
	}
}

func TestProject_CreateUpdateDestroy_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: projectFullConfig,
			Check:  testlib.CheckServerState("multica_project.test", cli.ProjectGet, expectFullProject),
		},
		{
			Config: projectMinimalConfig,
			// An update in place, not a replacement, so the provider's
			// Update is what changed the server.
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_project.test", plancheck.ResourceActionUpdate),
				},
			},
			Check: testlib.CheckServerState("multica_project.test", cli.ProjectGet, expectMinimalProject),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
		CheckDestroy:             testlib.CheckDestroyed("multica_project", cli.ProjectGet),
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
}
