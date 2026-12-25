//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// projectResourceLabelConfig attaches a repository labelled label to a
// project and leaves position unset, so it is unmanaged.
func projectResourceLabelConfig(label string) string {
	return fmt.Sprintf(`
resource "multica_project" "test" {
  title = "e2e-unmanaged-project-resource"
}

resource "multica_project_resource" "test" {
  project_id    = multica_project.test.id
  resource_type = "github_repo"
  resource_ref  = jsonencode({ url = "https://github.com/LNSD/terraform-provider-multica" })
  label         = %q
}
`, label)
}

// moveProjectResourceInMultica changes, through the CLI, the position the
// configuration leaves unset, as a user would in the UI.
func moveProjectResourceInMultica(t *testing.T, cli *multicacli.CLI, projectID, id *string) func() {
	t.Helper()
	return func() {
		if err := cli.ProjectResourceUpdate(t.Context(), *projectID, *id, "--position", "3"); err != nil {
			t.Fatalf("moving the project resource in Multica: %v", err)
		}
	}
}

// expectProjectResourceEditsKept expects the server to keep what
// moveProjectResourceInMultica set.
func expectProjectResourceEditsKept(attached multicacli.ProjectResource) []testlib.Field {
	return []testlib.Field{
		{Name: "label", Got: testlib.Optional(attached.Label), Want: "relabelled"},
		{Name: "position", Got: fmt.Sprint(attached.Position), Want: "3"},
	}
}

func TestProjectResource_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var projectID, id string
	final := multicatest.NewState("relabelled")
	relabelling := multicatest.NewPlan("relabelling")
	relabelled := testlib.NewSnapshot[multicacli.ProjectResource]("relabelled")
	steps := []resource.TestStep{
		{
			Config: projectResourceLabelConfig("first"),
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureID("multica_project.test", &projectID),
				testlib.CaptureID("multica_project_resource.test", &id),
			},
		},
		{
			// A new label is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:        moveProjectResourceInMultica(t, cli, &projectID, &id),
			Config:           projectResourceLabelConfig("relabelled"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{relabelling.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{
				relabelled.Record("multica_project_resource.test", func(ctx context.Context, id string) (multicacli.ProjectResource, error) {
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
	relabelling.Check(t, expectUpdateInPlace("multica_project_resource.test")...)
	relabelled.Check(t, expectProjectResourceEditsKept)
	testlib.AssertDestroyed(t, final, "multica_project", cli.ProjectGet)
}
