//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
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

// projectLeadAgentConfig declares an agent and a project that leaves its Lead
// Agent and check-in unset, so they are unmanaged.
func projectLeadAgentConfig(title string) string {
	return fmt.Sprintf(`
resource "multica_agent" "lead" {
  name       = "e2e-project-lead"
  runtime_id = %q
}

resource "multica_project" "test" {
  title = %q
}
`, os.Getenv(e2eRuntimeEnv), title)
}

// setLeadAgentInMultica gives the project *projectID a Lead Agent that checks
// in every 30 minutes, as a user would in the UI. The CLI cannot set the
// check-in, so this calls the API.
func setLeadAgentInMultica(t *testing.T, projectID, agentID *string) func() {
	t.Helper()
	return func() {
		url := os.Getenv(multicatest.EnvServerURL) + "/api/projects/" + *projectID
		body := map[string]any{"lead_agent_id": *agentID, "checkin_enabled": true, "checkin_interval_seconds": 1800}
		err := multicatest.SendJSON(t.Context(), multicatest.APIRequest{
			Method:      http.MethodPut,
			URL:         url,
			Token:       os.Getenv(multicatest.EnvToken),
			WorkspaceID: os.Getenv(multicatest.EnvWorkspace),
			Body:        body,
		}, nil)
		if err != nil {
			t.Fatalf("setting the Lead Agent in Multica: %v", err)
		}
	}
}

// expectLeadAgentKept expects the server to keep what setLeadAgentInMultica
// set.
func expectLeadAgentKept(agentID string) func(multicacli.Project) []testlib.Field {
	return func(project multicacli.Project) []testlib.Field {
		enabled, interval := false, int64(0)
		if project.CheckinEnabled != nil {
			enabled = *project.CheckinEnabled
		}
		if project.CheckinIntervalSeconds != nil {
			interval = *project.CheckinIntervalSeconds
		}
		return []testlib.Field{
			{Name: "title", Got: project.Title, Want: "e2e-lead-agent-renamed"},
			{Name: "lead_agent_id", Got: testlib.Optional(project.LeadAgentID), Want: agentID},
			{Name: "checkin_enabled", Got: fmt.Sprint(enabled), Want: "true"},
			{Name: "checkin_interval_seconds", Got: fmt.Sprint(interval), Want: "1800"},
		}
	}
}

func TestProject_LeadAgentSetInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var projectID, agentID string
	final := multicatest.NewState("renamed")
	reapplying := multicatest.NewPlan("reapplying")
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.Project]("renamed")
	steps := []resource.TestStep{
		{
			Config: projectLeadAgentConfig("e2e-lead-agent"),
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureID("multica_project.test", &projectID),
				testlib.CaptureID("multica_agent.lead", &agentID),
			},
		},
		{
			// The edits are not drift: the attributes are unmanaged.
			PreConfig:        setLeadAgentInMultica(t, &projectID, &agentID),
			Config:           projectLeadAgentConfig("e2e-lead-agent"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{reapplying.Record()}},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:            projectLeadAgentConfig("e2e-lead-agent-renamed"),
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
	reapplying.Check(t, plancheck.ExpectEmptyPlan())
	renaming.Check(t, expectUpdateInPlace("multica_project.test")...)
	renamed.Check(t, expectLeadAgentKept(agentID))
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
	var projectID string
	attached := testlib.NewSnapshot[multicacli.ProjectResource]("created")
	steps := []resource.TestStep{
		{
			Config: projectPrivateWithRepoConfig,
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureID("multica_project.test", &projectID),
				project.Record("multica_project.test", cli.ProjectGet),
				attached.Record("multica_project_resource.test", func(ctx context.Context, id string) (multicacli.ProjectResource, error) {
					return cli.ProjectResourceGet(ctx, projectID, id)
				}),
				final.Record(),
			},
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
	attached.Check(t, func(attached multicacli.ProjectResource) []testlib.Field {
		var ref struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(attached.ResourceRef, &ref); err != nil {
			t.Errorf("created: resource_ref: %v", err)
		}
		return []testlib.Field{
			{Name: "resource_ref.url", Got: ref.URL, Want: "https://github.com/LNSD/terraform-provider-multica"},
			{Name: "label", Got: testlib.Optional(attached.Label), Want: "provider"},
		}
	})
	testlib.AssertDestroyed(t, final, "multica_project", cli.ProjectGet)
}
