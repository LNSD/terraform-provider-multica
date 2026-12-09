//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	final := multicatest.NewState("updated")
	updating := multicatest.NewPlan("updating")
	created := testlib.NewSnapshot[multicacli.Project]("created")
	updated := testlib.NewSnapshot[multicacli.Project]("updated")
	steps := []resource.TestStep{
		{
			Config:            projectFullConfig,
			ConfigStateChecks: []statecheck.StateCheck{created.Record("multica_project.test", cli.ProjectGet)},
		},
		{
			Config:            projectMinimalConfig,
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record("multica_project.test", cli.ProjectGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t, expectFullProject)
	updating.Check(t, expectUpdateInPlace("multica_project.test")...)
	updated.Check(t, expectMinimalProject)
	testlib.AssertDestroyed(t, final, "multica_project", cli.ProjectGet)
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
// configuration leaves unset on the project *id, as a user would in the UI.
// The CLI cannot set a priority.
func editProjectInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		err := cli.ProjectUpdate(t.Context(), *id,
			"--description", "set in the UI",
			"--icon", "🚧",
			"--status", "in_progress",
			"--start-date", "2027-01-01",
			"--due-date", "2027-02-28",
		)
		if err != nil {
			t.Fatalf("editing the project in Multica: %v", err)
		}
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
	var id string
	final := multicatest.NewState("renamed")
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.Project]("renamed")
	steps := []resource.TestStep{
		{
			Config:            projectTitleOnlyConfig("e2e-project"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_project.test", &id)},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:         editProjectInMultica(t, cli, &id),
			Config:            projectTitleOnlyConfig("e2e-project-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_project.test", cli.ProjectGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	renaming.Check(t, expectUpdateInPlace("multica_project.test")...)
	renamed.Check(t, expectProjectEditsKept)
	testlib.AssertDestroyed(t, final, "multica_project", cli.ProjectGet)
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
	final := multicatest.NewState("created")
	project := testlib.NewSnapshot[multicacli.Project]("created")
	attached := &projectResourceSnapshot{step: "created"}
	steps := []resource.TestStep{
		{
			Config: projectPrivateWithRepoConfig,
			ConfigStateChecks: append([]statecheck.StateCheck{
				project.Record("multica_project.test", cli.ProjectGet),
				final.Record(),
			}, attached.Record(cli, "multica_project_resource.test")...),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	project.Check(t, func(project multicacli.Project) []testlib.Field {
		return []testlib.Field{{Name: "visibility", Got: project.Visibility, Want: "private"}}
	})
	attached.checkRepo(t)
	testlib.AssertDestroyed(t, final, "multica_project", cli.ProjectGet)
}

// projectResourceSnapshot records, at the step it is in, the project
// resources the server lists on the project of a multica_project_resource,
// and that resource's ID.
type projectResourceSnapshot struct {
	step, id, projectID string
	resources           []multicacli.ProjectResource
	err                 error
}

// Record captures the ID and project of the project resource at address,
// then lists its project's resources through cli.
func (s *projectResourceSnapshot) Record(cli *multicacli.CLI, address string) []statecheck.StateCheck {
	return []statecheck.StateCheck{
		testlib.CaptureID(address, &s.id),
		captureAttr(address, "project_id", &s.projectID),
		projectResourceRecorder{into: s, cli: cli},
	}
}

type projectResourceRecorder struct {
	into *projectResourceSnapshot
	cli  *multicacli.CLI
}

func (r projectResourceRecorder) CheckState(ctx context.Context, _ statecheck.CheckStateRequest, _ *statecheck.CheckStateResponse) {
	r.into.err = testlib.Eventually(ctx, func(ctx context.Context) error {
		resources, err := r.cli.ProjectResourceList(ctx, r.into.projectID)
		r.into.resources = resources
		return err
	})
}

// checkRepo fails t unless the recorded project resource is attached to its
// project with the github_repo URL and label of
// projectPrivateWithRepoConfig.
func (s *projectResourceSnapshot) checkRepo(t *testing.T) {
	t.Helper()
	if s.err != nil {
		t.Errorf("%s: %v", s.step, s.err)
		return
	}
	for _, found := range s.resources {
		if found.ID != s.id {
			continue
		}
		var ref struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(found.ResourceRef, &ref); err != nil {
			t.Errorf("%s: resource_ref: %v", s.step, err)
			return
		}
		if ref.URL != "https://github.com/LNSD/terraform-provider-multica" || testlib.Optional(found.Label) != "provider" {
			t.Errorf("%s, on the server: url = %q, label = %q, want the provider repository labelled provider", s.step, ref.URL, testlib.Optional(found.Label))
		}
		return
	}
	t.Errorf("%s: project resource %s is not attached to project %s on the server", s.step, s.id, s.projectID)
}
