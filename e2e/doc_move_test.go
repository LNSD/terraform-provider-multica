//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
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

// moveIntoDestInMultica moves the doc and the folder into
// multica_doc_folder.dest through the CLI, as a user would in the UI.
func moveIntoDestInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		destID, err := testlib.ResourceID(state, "multica_doc_folder.dest")
		if err != nil {
			return err
		}
		docID, err := testlib.ResourceID(state, "multica_doc.test")
		if err != nil {
			return err
		}
		folderID, err := testlib.ResourceID(state, "multica_doc_folder.test")
		if err != nil {
			return err
		}
		ctx := context.Background()
		if err := cli.DocMove(ctx, docID, destID); err != nil {
			return err
		}
		return cli.DocFolderMove(ctx, folderID, destID)
	}
}

// checkInDest checks that the doc or folder at address is in
// multica_doc_folder.dest on the server.
func checkInDest(cli *multicacli.CLI, address string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		destID, err := testlib.ResourceID(state, "multica_doc_folder.dest")
		if err != nil {
			return err
		}
		expect := func(entry multicacli.KnowledgeBaseEntry) []testlib.Field {
			// A doc is in its folder_id, a folder in its parent_id.
			got := testlib.Optional(entry.FolderID)
			if entry.ParentID != nil {
				got = *entry.ParentID
			}
			return []testlib.Field{{Name: "folder", Got: got, Want: destID}}
		}
		return testlib.CheckServerState(address, cli.KnowledgeBaseEntryGet, expect)(state)
	}
}

// TestDocAndFolder_MovedInMultica_KeptByUnrelatedApply moves a doc and a
// folder through the CLI, then renames both: the moves are kept.
func TestDocAndFolder_MovedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: docMoveConfig(""),
			Check:  moveIntoDestInMultica(cli),
		},
		{
			Config:           docMoveConfig("-renamed"),
			ConfigPlanChecks: expectUpdateInPlace("multica_doc.test", "multica_doc_folder.test"),
			Check: resource.ComposeAggregateTestCheckFunc(
				checkInDest(cli, "multica_doc.test"),
				checkInDest(cli, "multica_doc_folder.test"),
			),
		},
	}

	//* When
	// No CheckDestroy: destroy only forgets a doc or folder, as Multica lets
	// only people signed in to the app delete them.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check, and failed t on a mismatch.
}
