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
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// projectResourceConfig is a project and a repository attached to it. ref is
// the HCL object of resource_ref.
func projectResourceConfig(title, ref, extra string) string {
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

func TestAccProjectResource_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	title := multicatest.Name("project-resource")
	created := multicatest.NewState("created")
	labelled := multicatest.NewState("labelled")
	unlabelled := multicatest.NewState("unlabelled")
	movedFirst := multicatest.NewState("moved first")
	steps := []resource.TestStep{
		{
			Config:            projectResourceConfig(title, `{ url = "https://github.com/LNSD/terraform-provider-multica" }`, ""),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{
			Config: projectResourceConfig(title, `{ url = "https://github.com/LNSD/infra", ref = "main" }`, `
  label    = "infra"
  position = 3`),
			ConfigStateChecks: []statecheck.StateCheck{labelled.Record()},
		},
		{
			// Removing the label clears it on the server.
			Config:            projectResourceConfig(title, `{ url = "https://github.com/LNSD/infra", ref = "main" }`, `position = 3`),
			ConfigStateChecks: []statecheck.StateCheck{unlabelled.Record()},
		},
		{
			// 0 is a position to send, not an unset one.
			Config:            projectResourceConfig(title, `{ url = "https://github.com/LNSD/infra", ref = "main" }`, `position = 0`),
			ConfigStateChecks: []statecheck.StateCheck{movedFirst.Record()},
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
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("position"), knownvalue.Int64Exact(0)),
		statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("label"), knownvalue.Null()),
	)
	labelled.Check(t,
		statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("label"), knownvalue.StringExact("infra")),
		statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("position"), knownvalue.Int64Exact(3)),
	)
	unlabelled.Check(t, statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("label"), knownvalue.Null()))
	movedFirst.Check(t, statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("position"), knownvalue.Int64Exact(0)))
	assertSameID(t, "multica_project_resource.test", created, labelled, unlabelled, movedFirst)
	assertDestroyed(t, movedFirst, "multica_project_resource", getProjectResource)
}

func TestAccProjectResource_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}

resource "multica_project_resource" "test" {
  project_id    = multica_project.test.id
  resource_type = "github_repo"
  resource_ref  = jsonencode({ url = "https://github.com/LNSD/terraform-provider-multica" })
}
`, multicatest.Name("project-resource-deleted"))
	vanished := newRecreation("multica_project_resource.test")
	steps := vanished.steps(t, config,
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Projects.DeleteResource(ctx, client.ProjectID(attribute("project_id")), client.ProjectResourceID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_project_resource", getProjectResource)
}

// getProjectResource is the lookup assertDestroyed runs for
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

func TestAccProjectResource_Query_FindsProjectResource(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}

resource "multica_project_resource" "test" {
  project_id    = multica_project.test.id
  resource_type = "github_repo"
  resource_ref  = jsonencode({ url = "https://github.com/LNSD/terraform-provider-multica" })
}
`, multicatest.Name("project-resource-query"))
	var projectID, id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("project_id"), captureString{into: &projectID}),
				statecheck.ExpectKnownValue("multica_project_resource.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_project_resource", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_project_resource", map[string]knownvalue.Check{
		"project_id": expectCaptured{from: &projectID},
		"id":         expectCaptured{from: &id},
	})...)
	assertDestroyed(t, created, "multica_project_resource", getProjectResource)
}
