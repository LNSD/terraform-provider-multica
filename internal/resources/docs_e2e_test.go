package resources_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// docConfig declares a folder and a doc, inside the folder when inFolder.
func docConfig(prefix, title, content string, inFolder bool) string {
	return docConfigContent(prefix, title, strconv.Quote(content), inFolder)
}

// docConfigContent is docConfig with the doc's content given as an HCL
// expression, such as a file() call.
func docConfigContent(prefix, title, content string, inFolder bool) string {
	folderID := `""`
	if inFolder {
		folderID = "multica_doc_folder.test.id"
	}
	return fmt.Sprintf(`
resource "multica_doc_folder" "test" {
  title = "%[1]s"
}

resource "multica_doc" "test" {
  title     = %[2]q
  content   = %[3]s
  folder_id = %[4]s
}
`, prefix, title, content, folderID)
}

func TestAccDoc_CreateUpdateMoveImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	prefix := testName("doc")
	contentFile := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(contentFile, []byte("# Second"), 0o600); err != nil {
		t.Fatal(err)
	}
	created := multicatest.NewState("created")
	updating := multicatest.NewPlan("updating")
	updated := multicatest.NewState("updated")
	moving := multicatest.NewPlan("moving")
	moved := multicatest.NewState("moved")
	steps := []resource.TestStep{
		{Config: docConfig(prefix, prefix, "# First", false), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{
			// The content is uploaded from a file on disk.
			Config:            docConfigContent(prefix, prefix+"-renamed", fmt.Sprintf("file(%q)", contentFile), false),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{
			Config:            docConfig(prefix, prefix+"-renamed", "# Second", true),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{moving.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{moved.Record()},
		},
		{ResourceName: "multica_doc.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_doc.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_doc.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_doc.test", tfjsonpath.New("content"), knownvalue.StringExact("# First")),
		statecheck.ExpectKnownValue("multica_doc.test", tfjsonpath.New("folder_id"), knownvalue.StringExact("")),
	)
	updating.Check(t, plancheck.ExpectResourceAction("multica_doc.test", plancheck.ResourceActionUpdate))
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_doc.test", tfjsonpath.New("title"), knownvalue.StringExact(prefix+"-renamed")),
		statecheck.ExpectKnownValue("multica_doc.test", tfjsonpath.New("content"), knownvalue.StringExact("# Second")),
	)
	// A move keeps the revision, so it stays known.
	moving.Check(t, plancheck.ExpectKnownValue("multica_doc.test", tfjsonpath.New("revision"), knownvalue.NotNull()))
	moved.Check(t, statecheck.CompareValuePairs(
		"multica_doc.test", tfjsonpath.New("folder_id"),
		"multica_doc_folder.test", tfjsonpath.New("id"),
		compare.ValuesSame(),
	))
	// Destroy leaves the doc in Multica: a token cannot delete it.
	assertLeftInPlace(t, moved, "multica_doc", getDoc)
}

func TestAccDoc_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	useOwnWorkspace(t, "doc-deleted")
	prefix := testName("doc-deleted")
	vanished := newRecreation("multica_doc.test")
	steps := vanished.steps(t, docConfig(prefix, prefix, "# First", false),
		func(ctx context.Context, _ *client.Client, attribute func(string) string) error {
			deleteInOwnWorkspace(ctx, t, "/api/docs/"+attribute("id"))
			return nil
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	// Destroy leaves the doc in Multica: a token cannot delete it.
	assertLeftInPlace(t, vanished.recreated, "multica_doc", getDoc)
}

func TestAccDoc_EditedBetweenPlanAndApply_FailsApply(t *testing.T) {
	//* Given
	prefix := testName("doc-edit")
	planned := "# Doc\n\nIntro.\n\nBody."
	fromApp := "# Doc\n\nIntro from the app.\n\nBody."
	fromTerraform := "# Doc\n\nIntro.\n\nBody from Terraform."
	var failed multicatest.Errors
	restored := multicatest.NewState("restored")
	steps := []resource.TestStep{
		{
			Config: docConfig(prefix, prefix, planned, false),
		},
		{
			Config: docConfig(prefix, prefix, fromTerraform, false),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				// Runs after the plan and before the apply.
				PreApply: []plancheck.PlanCheck{editDoc{address: "multica_doc.test", content: fromApp}},
			},
		},
		{
			// The next plan sees the edit and puts the configured content back.
			Config:            docConfig(prefix, prefix, fromTerraform, false),
			ConfigStateChecks: []statecheck.StateCheck{restored.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// Multica refuses the stale revision, or, with live editing on, merges
	// the two edits, which touch different paragraphs.
	failed.Match(t, regexp.MustCompile(`resource\s+changed\s+since\s+it\s+was\s+loaded|Doc\s+changed\s+since\s+the\s+plan`))
	restored.Check(t, statecheck.ExpectKnownValue("multica_doc.test", tfjsonpath.New("content"), knownvalue.StringExact(fromTerraform)))
	// Destroy leaves the doc in Multica: a token cannot delete it.
	assertLeftInPlace(t, restored, "multica_doc", getDoc)
}

func TestAccDoc_EditedBeforeMove_NextPlanShowsEdit(t *testing.T) {
	//* Given
	prefix := testName("doc-move")
	restored := multicatest.NewState("restored")
	steps := []resource.TestStep{
		{
			Config: docConfig(prefix, prefix, "# Planned", false),
		},
		{
			Config: docConfig(prefix, prefix, "# Planned", true),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				// Runs after the plan and before the apply, which only moves.
				PreApply: []plancheck.PlanCheck{editDoc{address: "multica_doc.test", content: "# From the app"}},
			},
			// The plan after the apply sees the edit.
			ExpectNonEmptyPlan: true,
		},
		{
			// Applying again puts the configured content back.
			Config:            docConfig(prefix, prefix, "# Planned", true),
			ConfigStateChecks: []statecheck.StateCheck{restored.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	restored.Check(t, statecheck.ExpectKnownValue("multica_doc.test", tfjsonpath.New("content"), knownvalue.StringExact("# Planned")))
	// Destroy leaves the doc in Multica: a token cannot delete it.
	assertLeftInPlace(t, restored, "multica_doc", getDoc)
}

// editDoc is a plan check that edits the planned doc on the server, as a
// person would in the app between plan and apply.
type editDoc struct {
	address string
	content string
}

// CheckPlan saves content to the doc at address.
func (e editDoc) CheckPlan(ctx context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	for _, change := range req.Plan.ResourceChanges {
		if change.Address != e.address {
			continue
		}
		before, _ := change.Change.Before.(map[string]any)
		id, _ := before["id"].(string)
		// The plan's JSON numbers decode as json.Number.
		revision, err := strconv.ParseInt(fmt.Sprint(before["revision"]), 10, 64)
		var multicaClient *client.Client
		if err == nil {
			multicaClient, err = acceptanceClient()
		}
		if err == nil {
			_, err = multicaClient.Docs.Update(ctx, client.DocID(id), client.UpdateDocRequest{Content: &e.content, BaseRevision: revision})
		}
		resp.Error = err
		return
	}
	resp.Error = fmt.Errorf("%s is not in the plan", e.address)
}

// getDoc is the lookup assertLeftInPlace runs for multica_doc.
func getDoc(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Docs.Get(ctx, client.DocID(id))
	return err
}

func TestAccDoc_Query_FindsDoc(t *testing.T) {
	//* Given
	prefix := testName("doc-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: docConfig(prefix, prefix, "terraform acceptance test", false),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_doc.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_doc", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_doc", idOf(&id))...)
	assertLeftInPlace(t, created, "multica_doc", getDoc)
}
