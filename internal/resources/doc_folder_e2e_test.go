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
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	created := multicatest.NewState("created")
	moving := multicatest.NewPlan("moving")
	moved := multicatest.NewState("moved")
	unparented := multicatest.NewState("unparented")
	steps := []resource.TestStep{
		{Config: docFolderConfig(prefix, prefix, "a"), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{
			Config:            docFolderConfig(prefix, prefix+"-renamed", "b"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{moving.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{moved.Record()},
		},
		{Config: docFolderConfig(prefix, prefix+"-renamed", ""), ConfigStateChecks: []statecheck.StateCheck{unparented.Record()}},
		{ResourceName: "multica_doc_folder.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_doc_folder.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("title"), knownvalue.StringExact(prefix)),
	)
	moving.Check(t, plancheck.ExpectResourceAction("multica_doc_folder.test", plancheck.ResourceActionUpdate))
	moved.Check(t, statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("title"), knownvalue.StringExact(prefix+"-renamed")))
	unparented.Check(t, statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("parent_id"), knownvalue.StringExact("")))
	// Destroy leaves the folders in Multica: a token cannot delete them.
	assertLeftInPlace(t, unparented, "multica_doc_folder", getDocFolder)
}

func TestAccDocFolder_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	useOwnWorkspace(t, "folder-deleted")
	prefix := testName("folder-deleted")
	vanished := newRecreation("multica_doc_folder.test")
	steps := vanished.steps(t, docFolderConfig(prefix, prefix, "a"),
		func(ctx context.Context, _ *client.Client, attribute func(string) string) error {
			deleteInOwnWorkspace(ctx, t, "/api/doc-folders/"+attribute("id"))
			return nil
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	// Destroy leaves the folders in Multica: a token cannot delete them.
	assertLeftInPlace(t, vanished.recreated, "multica_doc_folder", getDocFolder)
}

// getDocFolder is the lookup assertLeftInPlace runs for multica_doc_folder.
func getDocFolder(ctx context.Context, c *client.Client, id string) error {
	_, err := c.DocFolders.Get(ctx, client.DocFolderID(id))
	return err
}

func TestAccDocFolder_Query_FindsDocFolder(t *testing.T) {
	//* Given
	title := testName("folder-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_doc_folder" "test" {
  title = %q
}
`, title),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_doc_folder.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_doc_folder", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_doc_folder", idOf(&id))...)
	assertLeftInPlace(t, created, "multica_doc_folder", getDocFolder)
}
