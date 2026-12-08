//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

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

// projectMinimalConfig clears the description and due date with "".
const projectMinimalConfig = `
resource "multica_project" "test" {
  title       = "e2e-project-renamed"
  description = ""
  due_date    = ""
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

// projectTitleOnlyConfig declares a project that sets only its title, so
// every other attribute is unmanaged.
func projectTitleOnlyConfig(title string) string {
	return fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}
`, title)
}

// editProjectInMultica changes, through the CLI, the attributes the
// configuration leaves unset, as a user would in the UI. The CLI cannot set
// a priority.
func editProjectInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		id := state.RootModule().Resources["multica_project.test"].Primary.ID
		return cli.Run(context.Background(), nil, "project", "update", id,
			"--description", "set in the UI",
			"--icon", "🚧",
			"--status", "in_progress",
			"--start-date", "2027-01-01",
			"--due-date", "2027-02-28",
			"--output", "json",
		)
	}
}

// expectProjectEditsKept expects the server to keep what
// editProjectInMultica set.
func expectProjectEditsKept(project multicacli.Project) []testlib.Field {
	return []testlib.Field{
		{Name: "title", Got: project.Title, Want: "e2e-project-renamed"},
		{Name: "description", Got: testlib.Optional(project.Description), Want: "set in the UI"},
		{Name: "icon", Got: testlib.Optional(project.Icon), Want: "🚧"},
		{Name: "status", Got: project.Status, Want: "in_progress"},
		{Name: "start_date", Got: testlib.Optional(project.StartDate), Want: "2027-01-01"},
		{Name: "due_date", Got: testlib.Optional(project.DueDate), Want: "2027-02-28"},
	}
}

func TestProject_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: projectTitleOnlyConfig("e2e-project"),
			Check:  editProjectInMultica(cli),
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config: projectTitleOnlyConfig("e2e-project-renamed"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_project.test", plancheck.ResourceActionUpdate),
				},
			},
			Check: testlib.CheckServerState("multica_project.test", cli.ProjectGet, expectProjectEditsKept),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}

const projectPrivateWithRepoConfig = `
resource "multica_project" "test" {
  title      = "e2e-private-project"
  visibility = "private"
  member_ids = []
}

resource "multica_project_resource" "test" {
  project_id    = multica_project.test.id
  resource_type = "github_repo"
  resource_ref  = jsonencode({ url = "https://github.com/LNSD/terraform-provider-multica" })
  label         = "provider"
}
`

func TestProject_PrivateWithResource_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	expectPrivate := func(project multicacli.Project) []testlib.Field {
		return []testlib.Field{{Name: "visibility", Got: project.Visibility, Want: "private"}}
	}
	steps := []resource.TestStep{
		{
			Config: projectPrivateWithRepoConfig,
			Check: resource.ComposeAggregateTestCheckFunc(
				testlib.CheckServerState("multica_project.test", cli.ProjectGet, expectPrivate),
				checkProjectResourceOnServer(cli, "multica_project_resource.test"),
			),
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

// checkProjectResourceOnServer checks through the CLI that the project
// resource at address is attached to its project with the github_repo URL
// and label of projectPrivateWithRepoConfig.
func checkProjectResourceOnServer(cli *multicacli.CLI, address string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		attributes := state.RootModule().Resources[address].Primary.Attributes
		return testlib.Eventually(func(ctx context.Context) error {
			resources, err := cli.ProjectResourceList(ctx, attributes["project_id"])
			if err != nil {
				return err
			}
			for _, found := range resources {
				if found.ID != attributes["id"] {
					continue
				}
				var ref struct {
					URL string `json:"url"`
				}
				if err := json.Unmarshal(found.ResourceRef, &ref); err != nil {
					return err
				}
				if ref.URL != "https://github.com/LNSD/terraform-provider-multica" || testlib.Optional(found.Label) != "provider" {
					return fmt.Errorf("%s on the server: url = %q, label = %q", address, ref.URL, testlib.Optional(found.Label))
				}
				return nil
			}
			return fmt.Errorf("%s is not attached to project %s on the server", address, attributes["project_id"])
		})
	}
}
