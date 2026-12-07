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
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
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
	steps := []resource.TestStep{
		{
			Config: reposConfig("first"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("id"), knownvalue.StringExact(os.Getenv("MULTICA_WORKSPACE"))),
				statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos"), knownvalue.ListSizeExact(2)),
				statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos").AtSliceIndex(1).AtMapKey("description"), knownvalue.StringExact("")),
			},
		},
		{
			Config:            reposConfig("second"),
			ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos").AtSliceIndex(0).AtMapKey("description"), knownvalue.StringExact("second"))},
		},
		{
			ResourceName:      "multica_repos.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_repos.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkWorkspaceReposCleared,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// setWorkspaceRepos registers repos with the test workspace outside
// Terraform, as a user would in the UI.
func setWorkspaceRepos(t *testing.T, repos []client.WorkspaceRepo) {
	t.Helper()
	multicaClient, err := client.New(client.Config{
		ServerURL:   os.Getenv("MULTICA_SERVER_URL"),
		Token:       os.Getenv("MULTICA_TOKEN"),
		WorkspaceID: client.WorkspaceID(os.Getenv("MULTICA_WORKSPACE")),
	})
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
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
	existingURL := "https://example.com/tf-acc/existing.git"
	addedURL := "https://example.com/tf-acc/added.git"
	existing := []client.WorkspaceRepo{{URL: existingURL}}
	steps := []resource.TestStep{
		{
			PreConfig:   func() { setWorkspaceRepos(t, existing) },
			Config:      reposConfig("first"),
			ExpectError: regexp.MustCompile(`terraform import multica_repos\.<name>`),
		},
		// An import block, not an ImportState step: after an ExpectError step
		// the ImportState step fails in the harness with an inconsistent
		// dependency lock file.
		{
			Config: reposImportExistingConfig(os.Getenv("MULTICA_WORKSPACE"), existingURL, addedURL),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos"), knownvalue.ListSizeExact(2)),
				statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos").AtSliceIndex(0).AtMapKey("url"), knownvalue.StringExact(existingURL)),
				statecheck.ExpectKnownValue("multica_repos.test", tfjsonpath.New("repos").AtSliceIndex(1).AtMapKey("url"), knownvalue.StringExact(addedURL)),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkWorkspaceReposCleared,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// checkWorkspaceReposCleared fails unless the workspace has no repositories,
// which is what destroying multica_repos leaves.
func checkWorkspaceReposCleared(_ *terraform.State) error {
	multicaClient, err := acceptanceClient()
	if err != nil {
		return err
	}
	workspace, err := multicaClient.Workspaces.Get(context.Background(), multicaClient.WorkspaceID())
	if err != nil {
		return err
	}
	if len(workspace.Repos) != 0 {
		return fmt.Errorf("workspace repos after destroy = %d, want 0", len(workspace.Repos))
	}
	return nil
}
