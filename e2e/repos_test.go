//go:build e2e

package e2e

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

// repoOneURL is the repository editReposInMultica describes.
const repoOneURL = "https://example.com/e2e/one.git"

// reposConfig declares repoOneURL and a second repository named name, so
// renaming it rewrites the list while leaving the descriptions unset.
func reposConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_repos" "test" {
  repos = [
    { url = %q },
    { url = "https://example.com/e2e/%s.git" },
  ]
}
`, repoOneURL, name)
}

// editReposInMultica describes repoOneURL through the CLI, as a user would
// in the UI. The CLI cannot edit a registered repository, so it removes it
// and adds it back with a description; the repository moves to the end.
func editReposInMultica(ctx context.Context, cli *multicacli.CLI) error {
	if err := cli.RepoRemove(ctx, repoOneURL); err != nil {
		return err
	}
	return cli.RepoAdd(ctx, repoOneURL, "--description", "set in the UI")
}

// checkRepoOneDescription checks that the server keeps the description
// editReposInMultica set.
func checkRepoOneDescription(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(*terraform.State) error {
		return testlib.Eventually(func(ctx context.Context) error {
			repo, err := cli.RepoGet(ctx, repoOneURL)
			if err != nil {
				return err
			}
			if got := testlib.Optional(repo.Description); got != "set in the UI" {
				return fmt.Errorf("%s on the server: description = %q, want %q", repoOneURL, got, "set in the UI")
			}
			return nil
		})
	}
}

// checkRepoOneRemoved checks that destroy removed repoOneURL from the
// workspace.
func checkRepoOneRemoved(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(*terraform.State) error {
		return testlib.Eventually(func(ctx context.Context) error {
			_, err := cli.RepoGet(ctx, repoOneURL)
			if !errors.Is(err, multicacli.ErrNotFound) {
				return fmt.Errorf("%s after destroy: err = %v, want not found", repoOneURL, err) //nolint:errorlint // err may be nil, and the message only reports it
			}
			return nil
		})
	}
}

func TestRepos_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: reposConfig("two"),
		},
		{
			// Unlike the other tests, the edit runs before this step, not as
			// a check of the first: it changes the order of the list the
			// configuration manages, which the refresh after a step would
			// report as drift.
			PreConfig: func() {
				if err := editReposInMultica(t.Context(), cli); err != nil {
					t.Fatal(err)
				}
			},
			// Renaming the second repository is an update in place, which
			// must not send the description the configuration leaves unset.
			Config:           reposConfig("three"),
			ConfigPlanChecks: expectUpdateInPlace("multica_repos.test"),
			Check:            checkRepoOneDescription(cli),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
		CheckDestroy:             checkRepoOneRemoved(cli),
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
}
