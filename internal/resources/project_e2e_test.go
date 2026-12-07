package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestAccProject_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	title := fmt.Sprintf("tf-acc-project-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title       = %q
  description = "terraform acceptance test"
  icon        = "🧪"
  status      = "in_progress"
  priority    = "high"
  start_date  = "2026-12-01"
  due_date    = "2027-01-31"
}
`, title),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("status"), knownvalue.StringExact("in_progress")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("due_date"), knownvalue.StringExact("2027-01-31")),
			},
		},
		{
			// Removing the optional attributes clears them on the server.
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}
`, title+"-renamed"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("title"), knownvalue.StringExact(title+"-renamed")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("status"), knownvalue.StringExact("planned")),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("description"), knownvalue.Null()),
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("due_date"), knownvalue.Null()),
			},
		},
		{
			ResourceName:      "multica_project.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_project.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_project", getProject),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccProject_RemovedBlock_RefusesDestroy(t *testing.T) {
	//* Given
	title := fmt.Sprintf("tf-acc-protected-%d", os.Getpid())
	config := func(protected bool) string {
		return fmt.Sprintf(`
resource "multica_project" "test" {
  title               = %q
  deletion_protection = %t
}
`, title, protected)
	}
	steps := []resource.TestStep{
		{Config: config(true)},
		{
			// Removing the block, as a refactor without a moved block does,
			// plans a destroy that deletion_protection refuses.
			Config:      `# multica_project.test removed`,
			ExpectError: regexp.MustCompile(`Deletion protection is enabled`),
		},
		{Config: config(false)},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_project", getProject),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the destroy was refused, and the
	// final destroy, with protection off, succeeded.
}

// getProject is the lookup checkDestroyed runs for multica_project.
func getProject(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Projects.Get(ctx, client.ProjectID(id))
	return err
}

func TestAccProject_Query_FindsProject(t *testing.T) {
	//* Given
	title := fmt.Sprintf("tf-acc-project-query-%d", os.Getpid())
	var id string
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}
`, title),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_project.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryFinds("multica_project", idOf(&id)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		CheckDestroy:             checkDestroyed(t, "multica_project", getProject),
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
