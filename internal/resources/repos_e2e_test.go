package resources_test

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func reposConfig(description string) string {
	return fmt.Sprintf(`
resource "multica_repos" "test" {
  repos = [
    { url = "https://example.com/tf-acc/one.git", description = %q },
    { url = "https://example.com/tf-acc/two.git" },
  ]
}
`, description)
}

// The test replaces the workspace's repository list, so run it only against
// a disposable workspace.
func TestAccRepos_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	created := multicatest.NewState("created")
	updating := multicatest.NewPlan("updating")
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: reposConfig("first"), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{
			Config:            reposConfig("second"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{ResourceName: "multica_repos.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_repos.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("id"), knownvalue.StringExact(os.Getenv(multicatest.EnvWorkspace))),
		statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos"), knownvalue.ListSizeExact(2)),
		statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos").AtSliceIndex(1).AtMapKey("description"), knownvalue.StringExact("")),
	)
	updating.Check(t, plancheck.ExpectResourceAction("multica_repos.test", plancheck.ResourceActionUpdate))
	updated.Check(t, statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos").AtSliceIndex(0).AtMapKey("description"), knownvalue.StringExact("second")))
	assertWorkspaceReposCleared(t)
}

// setWorkspaceRepos registers repos with the test workspace outside
// Terraform, as a user would in the UI.
func setWorkspaceRepos(t *testing.T, repos []client.WorkspaceRepo) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	if err := multicaClient.Workspaces.SetRepos(t.Context(), repos); err != nil {
		t.Fatalf("SetRepos() error = %v", err)
	}
}

func reposImportExistingConfig(workspaceID, existingURL, addedURL string) string {
	return fmt.Sprintf(`
import {
  to = multica_repos.test
  id = %q
}

resource "multica_repos" "test" {
  repos = [
    { url = %q },
    { url = %q },
  ]
}
`, workspaceID, existingURL, addedURL)
}

// The test replaces the workspace's repository list, so run it only against
// a disposable workspace.
func TestAccRepos_CreateOverExistingRepos_RefusesThenImportKeepsThem(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	existingURL := "https://example.com/tf-acc/existing.git"
	addedURL := "https://example.com/tf-acc/added.git"
	existing := []client.WorkspaceRepo{{URL: existingURL}}
	var failed multicatest.Errors
	imported := multicatest.NewState("imported")
	steps := []resource.TestStep{
		{
			PreConfig: func() { setWorkspaceRepos(t, existing) },
			Config:    reposConfig("first"),
		},
		// An import block, not an ImportState step: after a failed step the
		// ImportState step fails in the harness with an inconsistent
		// dependency lock file.
		{
			Config:            reposImportExistingConfig(os.Getenv(multicatest.EnvWorkspace), existingURL, addedURL),
			ConfigStateChecks: []statecheck.StateCheck{imported.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`terraform import multica_repos\.<name>`))
	imported.Check(t,
		statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos"), knownvalue.ListSizeExact(2)),
		statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos").AtSliceIndex(0).AtMapKey("url"), knownvalue.StringExact(existingURL)),
		statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos").AtSliceIndex(1).AtMapKey("url"), knownvalue.StringExact(addedURL)),
	)
	assertWorkspaceReposCleared(t)
}

// assertWorkspaceReposCleared fails t unless the workspace has no
// repositories, which is what destroying multica_repos leaves.
func assertWorkspaceReposCleared(t *testing.T) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	workspace, err := multicaClient.Workspaces.Get(t.Context(), multicaClient.WorkspaceID())
	if err != nil {
		t.Errorf("reading the workspace after destroy: %v", err)
		return
	}
	if len(workspace.Repos) != 0 {
		t.Errorf("workspace repos after destroy = %d, want 0", len(workspace.Repos))
	}
}
