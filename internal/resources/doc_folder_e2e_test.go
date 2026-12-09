package resources_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// docFolderConfig declares two top-level folders and a third one, titled
// title, inside the folder parent names ("" for the top level).
func docFolderConfig(prefix, title, parent string) string {
	parentID := `""`
	if parent != "" {
		parentID = "multica_doc_folder." + parent + ".id"
	}
	return fmt.Sprintf(`
resource "multica_doc_folder" "a" {
  title = "%[1]s-a"
}

resource "multica_doc_folder" "b" {
  title = "%[1]s-b"
}

resource "multica_doc_folder" "test" {
  title     = %[2]q
  parent_id = %[3]s
}
`, prefix, title, parentID)
}

func TestAccDocFolder_CreateRenameMoveImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	prefix := testName("folder")
	steps := []resource.TestStep{
		{
			Config: docFolderConfig(prefix, prefix, "a"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("title"), knownvalue.StringExact(prefix)),
			},
		},
		{
			Config: docFolderConfig(prefix, prefix+"-renamed", "b"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_doc_folder.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("title"), knownvalue.StringExact(prefix+"-renamed")),
			},
		},
		{
			Config: docFolderConfig(prefix, prefix+"-renamed", ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("parent_id"), knownvalue.StringExact("")),
			},
		},
		{ResourceName: "multica_doc_folder.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_doc_folder.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		// Destroy leaves the folders in Multica: a token cannot delete them.
		CheckDestroy: checkDocFolderLeftInPlace(t),
		Steps:        steps,
	})

	//* Then
	// resource.Test has run every step's checks and failed t on a mismatch.
}

// getDocFolder is the lookup checkLeftInPlace runs for multica_doc_folder.
func getDocFolder(ctx context.Context, c *client.Client, id string) error {
	_, err := c.DocFolders.Get(ctx, client.DocFolderID(id))
	return err
}

// checkDocFolderLeftInPlace is the CheckDestroy of every multica_doc_folder test.
func checkDocFolderLeftInPlace(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return checkLeftInPlace(t, "multica_doc_folder", getDocFolder)
}

func TestAccDocFolder_Query_FindsDocFolder(t *testing.T) {
	//* Given
	title := testName("folder-query")
	var id string
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_doc_folder" "test" {
  title = %q
}
`, title),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryFinds("multica_doc_folder", idOf(&id)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDocFolderLeftInPlace(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
