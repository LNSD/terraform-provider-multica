//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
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

// knowledgeBaseEntry is a doc or folder in `multica doc list`, with the
// folder it is in: "" at the top level.
type knowledgeBaseEntry struct {
	ID       string  `json:"id"`
	FolderID *string `json:"folder_id"`
	ParentID *string `json:"parent_id"`
}

// getKnowledgeBaseEntry reads the doc or folder with the ID through
// `multica doc list`, which lists both.
func getKnowledgeBaseEntry(cli *multicacli.CLI) testlib.GetFunc[knowledgeBaseEntry] {
	return func(ctx context.Context, id string) (knowledgeBaseEntry, error) {
		var list struct {
			Docs    []knowledgeBaseEntry `json:"docs"`
			Folders []knowledgeBaseEntry `json:"folders"`
		}
		if err := cli.Run(ctx, &list, "doc", "list", "--output", "json"); err != nil {
			return knowledgeBaseEntry{}, err
		}
		for _, entry := range append(list.Docs, list.Folders...) {
			if entry.ID == id {
				return entry, nil
			}
		}
		return knowledgeBaseEntry{}, fmt.Errorf("doc or folder %s: %w", id, multicacli.ErrNotFound)
	}
}

// expectIn checks that a doc or folder is in the folder destID names.
func expectIn(destID *string) func(knowledgeBaseEntry) []testlib.Field {
	return func(entry knowledgeBaseEntry) []testlib.Field {
		got := ""
		if entry.FolderID != nil {
			got = *entry.FolderID
		}
		if entry.ParentID != nil {
			got = *entry.ParentID
		}
		return []testlib.Field{{Name: "folder", Got: got, Want: *destID}}
	}
}

// TestDocAndFolder_MovedInMultica_KeptByUnrelatedApply moves a doc and a
// folder through the CLI, then renames both: the moves are kept.
func TestDocAndFolder_MovedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var destID, docID, folderID string
	steps := []resource.TestStep{
		{
			Config: docMoveConfig(""),
			Check: func(state *terraform.State) error {
				resources := state.RootModule().Resources
				destID = resources["multica_doc_folder.dest"].Primary.ID
				docID = resources["multica_doc.test"].Primary.ID
				folderID = resources["multica_doc_folder.test"].Primary.ID
				return nil
			},
		},
		{
			PreConfig: func() {
				if err := cli.Run(t.Context(), nil, "doc", "move", docID, "--folder", destID, "--output", "json"); err != nil {
					t.Fatal(err)
				}
				if err := cli.Run(t.Context(), nil, "doc", "folder", "move", folderID, "--parent", destID, "--output", "json"); err != nil {
					t.Fatal(err)
				}
			},
			Config: docMoveConfig("-renamed"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_doc.test", plancheck.ResourceActionUpdate),
					plancheck.ExpectResourceAction("multica_doc_folder.test", plancheck.ResourceActionUpdate),
				},
			},
			Check: resource.ComposeAggregateTestCheckFunc(
				testlib.CheckServerState("multica_doc.test", getKnowledgeBaseEntry(cli), expectIn(&destID)),
				testlib.CheckServerState("multica_doc_folder.test", getKnowledgeBaseEntry(cli), expectIn(&destID)),
			),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check, and failed t on a mismatch.
}
