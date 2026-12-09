//go:build e2e

package e2e

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// docMoveConfig declares a destination folder, and a doc and a folder that
// leave folder_id and parent_id unset; suffix changes their titles.
func docMoveConfig(suffix string) string {
	return fmt.Sprintf(`
resource "multica_doc_folder" "dest" {
  title = "e2e-move-dest"
}

resource "multica_doc" "test" {
  title   = "e2e-move-doc%[1]s"
  content = "# Moved in Multica"
}

resource "multica_doc_folder" "test" {
  title = "e2e-move-folder%[1]s"
}
`, suffix)
}

// moveIntoDestInMultica moves the doc *docID and the folder *folderID into
// the folder *destID through the CLI, as a user would in the UI.
func moveIntoDestInMultica(t *testing.T, cli *multicacli.CLI, destID, docID, folderID *string) func() {
	t.Helper()
	return func() {
		if err := cli.DocMove(t.Context(), *docID, *destID); err != nil {
			t.Fatalf("moving the doc in Multica: %v", err)
		}
		if err := cli.DocFolderMove(t.Context(), *folderID, *destID); err != nil {
			t.Fatalf("moving the folder in Multica: %v", err)
		}
	}
}

// expectInDest expects a doc or folder to be in the folder destID: a doc in
// its folder_id, a folder in its parent_id.
func expectInDest(destID string) func(multicacli.KnowledgeBaseEntry) []testlib.Field {
	return func(entry multicacli.KnowledgeBaseEntry) []testlib.Field {
		got := testlib.Optional(entry.FolderID)
		if entry.ParentID != nil {
			got = *entry.ParentID
		}
		return []testlib.Field{{Name: "folder", Got: got, Want: destID}}
	}
}

// TestDocAndFolder_MovedInMultica_KeptByUnrelatedApply moves a doc and a
// folder through the CLI, then renames both: the moves are kept.
func TestDocAndFolder_MovedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var destID, docID, folderID string
	renaming := multicatest.NewPlan("renaming")
	renamedDoc := testlib.NewSnapshot[multicacli.KnowledgeBaseEntry]("renamed doc")
	renamedFolder := testlib.NewSnapshot[multicacli.KnowledgeBaseEntry]("renamed folder")
	steps := []resource.TestStep{
		{
			Config: docMoveConfig(""),
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureID("multica_doc_folder.dest", &destID),
				testlib.CaptureID("multica_doc.test", &docID),
				testlib.CaptureID("multica_doc_folder.test", &folderID),
			},
		},
		{
			PreConfig:        moveIntoDestInMultica(t, cli, &destID, &docID, &folderID),
			Config:           docMoveConfig("-renamed"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{
				renamedDoc.Record("multica_doc.test", cli.KnowledgeBaseEntryGet),
				renamedFolder.Record("multica_doc_folder.test", cli.KnowledgeBaseEntryGet),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: destroy only forgets a doc or folder, as Multica
	// lets only people signed in to the app delete them.
	renaming.Check(t, expectUpdateInPlace("multica_doc.test", "multica_doc_folder.test")...)
	renamedDoc.Check(t, expectInDest(destID))
	renamedFolder.Check(t, expectInDest(destID))
}
