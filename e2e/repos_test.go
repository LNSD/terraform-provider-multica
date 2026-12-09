//go:build e2e

package e2e

import (
	"context"
	"errors"
	"fmt"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
func editReposInMultica(t *testing.T, cli *multicacli.CLI) func() {
	t.Helper()
	return func() {
		if err := cli.RepoRemove(t.Context(), repoOneURL); err != nil {
			t.Fatalf("removing %s in Multica: %v", repoOneURL, err)
		}
		if err := cli.RepoAdd(t.Context(), repoOneURL, "--description", "set in the UI"); err != nil {
			t.Fatalf("adding %s back in Multica: %v", repoOneURL, err)
		}
	}
}

// readRepoOne reads repoOneURL through the CLI.
func readRepoOne(cli *multicacli.CLI) func(context.Context, *tfjson.State) (multicacli.Repo, error) {
	return func(ctx context.Context, _ *tfjson.State) (multicacli.Repo, error) {
		return cli.RepoGet(ctx, repoOneURL)
	}
}

// expectRepoOneDescription expects the server to keep the description
// editReposInMultica set.
func expectRepoOneDescription(repo multicacli.Repo) []testlib.Field {
	return []testlib.Field{{Name: "description", Got: testlib.Optional(repo.Description), Want: "set in the UI"}}
}

// repoOneRemoved is a check for testlib.Eventually that fails until
// repoOneURL is gone from the workspace.
func repoOneRemoved(cli *multicacli.CLI) func(context.Context) error {
	return func(ctx context.Context) error {
		_, err := cli.RepoGet(ctx, repoOneURL)
		if !errors.Is(err, multicacli.ErrNotFound) {
			return fmt.Errorf("%s after destroy: err = %v, want not found", repoOneURL, err) //nolint:errorlint // err may be nil, and the message only reports it
		}
		return nil
	}
}

func TestRepos_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.Repo]("renamed")
	steps := []resource.TestStep{
		{
			Config: reposConfig("two"),
		},
		{
			// The edit changes the order of the list the configuration
			// manages, which runs before this step's plan.
			PreConfig: editReposInMultica(t, cli),
			// Renaming the second repository is an update in place, which
			// must not send the description the configuration leaves unset.
			Config:            reposConfig("three"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.RecordFunc(readRepoOne(cli))},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	renaming.Check(t, expectUpdateInPlace("multica_repos.test")...)
	renamed.Check(t, expectRepoOneDescription)
	if err := testlib.Eventually(t.Context(), repoOneRemoved(cli)); err != nil {
		t.Error(err)
	}
}
