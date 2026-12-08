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

// unmanagedCase is a resource whose attributes, left out of the
// configuration, are changed in Multica between two applies.
type unmanagedCase struct {
	address string
	// config renders the resource with name as its one changing attribute.
	config func(name string) string
	// change edits the attributes through the CLI, given the object's ID.
	change func(ctx context.Context, cli *multicacli.CLI, id string) error
	// get reads the object by ID; want lists what change set.
	get  func(cli *multicacli.CLI) testlib.GetFunc[map[string]any]
	want map[string]string
}

// getJSON reads an object through `multica <args> <id> --output json`.
func getJSON(args ...string) func(cli *multicacli.CLI) testlib.GetFunc[map[string]any] {
	return func(cli *multicacli.CLI) testlib.GetFunc[map[string]any] {
		return func(ctx context.Context, id string) (map[string]any, error) {
			var object map[string]any
			err := cli.Run(ctx, &object, append(append(args, id), "--output", "json")...)
			return object, err
		}
	}
}

var unmanagedCases = map[string]unmanagedCase{
	"issue_status": {
		address: "multica_issue_status.test",
		config: func(name string) string {
			return fmt.Sprintf(`
resource "multica_issue_status" "test" {
  name     = %q
  category = "started"
}
`, name)
		},
		change: func(ctx context.Context, cli *multicacli.CLI, id string) error {
			return cli.Run(ctx, nil, "issue-status", "update", id,
				"--description", "set in the UI", "--color", "#ef4444", "--icon", "half")
		},
		get:  getJSON("issue-status", "get"),
		want: map[string]string{"description": "set in the UI", "color": "#ef4444", "icon": "half"},
	},
	"label": {
		address: "multica_label.test",
		config: func(name string) string {
			return fmt.Sprintf(`
resource "multica_label" "test" {
  name  = %q
  color = "#3b82f6"
}
`, name)
		},
		change: func(ctx context.Context, cli *multicacli.CLI, id string) error {
			return cli.Run(ctx, nil, "label", "update", id, "--description", "set in the UI")
		},
		get:  getJSON("label", "get"),
		want: map[string]string{"description": "set in the UI"},
	},
	"property": {
		address: "multica_property.test",
		config: func(name string) string {
			return fmt.Sprintf(`
resource "multica_property" "test" {
  name = %q
  type = "text"
}
`, name)
		},
		change: func(ctx context.Context, cli *multicacli.CLI, id string) error {
			return cli.Run(ctx, nil, "property", "update", id, "--description", "set in the UI", "--icon", "flag")
		},
		get:  getJSON("property", "get"),
		want: map[string]string{"description": "set in the UI", "icon": "flag"},
	},
	"skill": {
		address: "multica_skill.test",
		config: func(name string) string {
			return fmt.Sprintf(`
resource "multica_skill" "test" {
  name    = %q
  content = "# e2e"
}
`, name)
		},
		change: func(ctx context.Context, cli *multicacli.CLI, id string) error {
			return cli.Run(ctx, nil, "skill", "update", id, "--description", "set in the UI")
		},
		get:  getJSON("skill", "get"),
		want: map[string]string{"description": "set in the UI"},
	},
	"runtime_profile": {
		address: "multica_runtime_profile.test",
		config: func(name string) string {
			return fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = "e2e"
}
`, name)
		},
		change: func(ctx context.Context, cli *multicacli.CLI, id string) error {
			return cli.Run(ctx, nil, "runtime", "profile", "update", id, "--description", "set in the UI")
		},
		get: func(cli *multicacli.CLI) testlib.GetFunc[map[string]any] {
			return func(ctx context.Context, id string) (map[string]any, error) {
				var profiles []map[string]any
				if err := cli.Run(ctx, &profiles, "runtime", "profile", "list", "--output", "json"); err != nil {
					return nil, err
				}
				for _, profile := range profiles {
					if profile["id"] == id {
						return profile, nil
					}
				}
				return nil, fmt.Errorf("runtime profile %q: %w", id, multicacli.ErrNotFound)
			}
		},
		want: map[string]string{"description": "set in the UI"},
	},
	"repos": {
		address: "multica_repos.test",
		// name is a second repository, so renaming it rewrites the list.
		config: func(name string) string {
			return fmt.Sprintf(`
resource "multica_repos" "test" {
  repos = [
    { url = "https://example.com/e2e/one.git" },
    { url = "https://example.com/e2e/%s.git" },
  ]
}
`, name)
		},
		// The CLI cannot edit a registered repository, so it removes and adds
		// it back with a description; the repository moves to the end.
		change: func(ctx context.Context, cli *multicacli.CLI, _ string) error {
			url := "https://example.com/e2e/one.git"
			if err := cli.Run(ctx, nil, "repo", "remove", url, "--output", "json"); err != nil {
				return err
			}
			return cli.Run(ctx, nil, "repo", "add", url, "--description", "set in the UI", "--output", "json")
		},
		get: func(cli *multicacli.CLI) testlib.GetFunc[map[string]any] {
			return func(ctx context.Context, _ string) (map[string]any, error) {
				var repos []map[string]any
				if err := cli.Run(ctx, &repos, "repo", "list", "--output", "json"); err != nil {
					return nil, err
				}
				for _, repo := range repos {
					if repo["url"] == "https://example.com/e2e/one.git" {
						return repo, nil
					}
				}
				return nil, fmt.Errorf("repository one.git: %w", multicacli.ErrNotFound)
			}
		},
		want: map[string]string{"description": "set in the UI"},
	},
}

// TestUnmanagedAttributes_ChangedInMultica_KeptByUnrelatedApply changes
// attributes the configuration leaves unset through the CLI, then applies a
// change to another attribute: the server keeps what the CLI set.
func TestUnmanagedAttributes_ChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	for name, tc := range unmanagedCases {
		t.Run(name, func(t *testing.T) {
			//* Given
			cli := newCLI(t)
			var id string
			steps := []resource.TestStep{
				{
					Config: tc.config("e2e-unmanaged-" + name),
					Check: func(state *terraform.State) error {
						id = state.RootModule().Resources[tc.address].Primary.ID
						return nil
					},
				},
				{
					PreConfig: func() {
						if err := tc.change(t.Context(), cli, id); err != nil {
							t.Fatal(err)
						}
					},
					Config: tc.config("e2e-unmanaged-" + name + "-renamed"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(tc.address, plancheck.ResourceActionUpdate),
						},
					},
					Check: testlib.CheckServerState(tc.address, tc.get(cli), func(object map[string]any) []testlib.Field {
						var fields []testlib.Field
						for field, want := range tc.want {
							fields = append(fields, testlib.Field{Name: field, Got: fmt.Sprint(object[field]), Want: want})
						}
						return fields
					}),
				},
			}

			//* When
			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: providerFactories,
				Steps:                    steps,
			})

			//* Then
			// resource.Test has run every step's Check, and failed t on a
			// mismatch.
		})
	}
}
