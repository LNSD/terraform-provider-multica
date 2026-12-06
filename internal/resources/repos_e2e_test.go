package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_repos.test", "id", os.Getenv("MULTICA_WORKSPACE")),
				resource.TestCheckResourceAttr("multica_repos.test", "repos.#", "2"),
				resource.TestCheckResourceAttr("multica_repos.test", "repos.1.description", ""),
			),
		},
		{
			Config: reposConfig("second"),
			Check:  resource.TestCheckResourceAttr("multica_repos.test", "repos.0.description", "second"),
		},
		{
			ResourceName:      "multica_repos.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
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
	if err := multicaClient.Workspaces.SetRepos(context.Background(), repos); err != nil {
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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_repos.test", "repos.#", "2"),
				resource.TestCheckResourceAttr("multica_repos.test", "repos.0.url", existingURL),
				resource.TestCheckResourceAttr("multica_repos.test", "repos.1.url", addedURL),
			),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
