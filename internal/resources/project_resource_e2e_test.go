package resources_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestAccProjectResource_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	title := testName("project-resource")
	config := func(ref, extra string) string {
		return fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}

resource "multica_project_resource" "test" {
  project_id    = multica_project.test.id
  resource_type = "github_repo"
  resource_ref  = jsonencode(%s)
  %s
}
`, title, ref, extra)
	}
	steps := []resource.TestStep{
		{
			Config: config(`{ url = "https://github.com/LNSD/terraform-provider-multica" }`, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("position"), knownvalue.Int64Exact(0)),
				statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("label"), knownvalue.Null()),
			},
		},
		{
			Config: config(`{ url = "https://github.com/LNSD/infra", ref = "main" }`, `
  label    = "infra"
  position = 3`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("label"), knownvalue.StringExact("infra")),
				statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("position"), knownvalue.Int64Exact(3)),
			},
		},
		{
			// Removing the label clears it on the server.
			Config: config(`{ url = "https://github.com/LNSD/infra", ref = "main" }`, `position = 3`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("label"), knownvalue.Null()),
			},
		},
		{
			ResourceName:      "multica_project_resource.test",
			ImportState:       true,
			ImportStateIdFunc: importID("multica_project_resource.test", "project_id", "id"),
			ImportStateVerify: true,
		},
		{ResourceName: "multica_project_resource.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkProjectResourceDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// getProjectResource is the lookup checkDestroyed runs for
// multica_project_resource.
func getProjectResource(ctx context.Context, c *client.Client, id string) error {
	projects, err := c.Projects.List(ctx)
	if err != nil {
		return err
	}
	for _, project := range projects {
		resources, err := c.Projects.ListResources(ctx, project.ID)
		if err != nil {
			return err
		}
		for _, found := range resources {
			if string(found.ID) == id {
				return nil
			}
		}
	}
	return &client.APIError{StatusCode: 404}
}

// checkProjectResourceDestroyed is the CheckDestroy of every multica_project_resource test.
func checkProjectResourceDestroyed(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return checkDestroyed(t, "multica_project_resource", getProjectResource)
}
