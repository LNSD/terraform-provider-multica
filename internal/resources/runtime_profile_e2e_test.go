package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// runtimeProfileMachine looks up the machine of the runtime that
// `just test-acceptance-workspace` registers.
const runtimeProfileMachine = `
data "multica_runtime" "machine" {
  name = "acceptance"
}
`

func TestAccRuntimeProfile_CreateUpdateDisableImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("profile")
	created := multicatest.NewState("created")
	updated := multicatest.NewState("updated")
	unset := multicatest.NewState("unset")
	steps := []resource.TestStep{
		{
			Config: runtimeProfileMachine + fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = data.multica_runtime.machine.daemon_id
}
`, name),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{
			Config: runtimeProfileMachine + fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude-wrapper"
  daemon_id    = data.multica_runtime.machine.daemon_id
  description  = "terraform acceptance test"
  fixed_args   = ["--verbose", "--model=sonnet"]
  enabled      = false
}
`, name+"-renamed"),
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{ResourceName: "multica_runtime_profile.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_runtime_profile.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// Removing enabled leaves it as it is; left unset, description,
			// fixed_args and enabled keep what the server holds.
			Config: runtimeProfileMachine + fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = data.multica_runtime.machine.daemon_id
}
`, name),
			ConfigStateChecks: []statecheck.StateCheck{unset.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("daemon_id"), knownvalue.StringExact("acceptance")),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("protocol_family"), knownvalue.StringExact("claude")),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("enabled"), knownvalue.Bool(true)),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListSizeExact(0)),
	)
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("display_name"), knownvalue.StringExact(name+"-renamed")),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("command_name"), knownvalue.StringExact("claude-wrapper")),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListSizeExact(2)),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args").AtSliceIndex(1), knownvalue.StringExact("--model=sonnet")),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("enabled"), knownvalue.Bool(false)),
	)
	unset.Check(t,
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListSizeExact(2)),
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("enabled"), knownvalue.Bool(false)),
	)
	assertSameID(t, "multica_runtime_profile.test", created, updated, unset)
	assertDestroyed(t, unset, "multica_runtime_profile", getRuntimeProfile)
}

func TestAccRuntimeProfile_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := runtimeProfileMachine + fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = data.multica_runtime.machine.daemon_id
}
`, multicatest.Name("profile-deleted"))
	vanished := newRecreation("multica_runtime_profile.test")
	steps := vanished.steps(t, config,
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.RuntimeProfiles.Delete(ctx, client.RuntimeProfileID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_runtime_profile", getRuntimeProfile)
}

func TestAccRuntimeProfile_EmptyCommandName_FailsPlan(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{
		{
			Config: `
resource "multica_runtime_profile" "test" {
  display_name = "tf-acc-profile-invalid"
  runtime_type = "claude"
  command_name = ""
  daemon_id    = "acceptance"
}
`,
			PlanOnly: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan is refused, so the test creates nothing.
	failed.Match(t, regexp.MustCompile(`The command_name is empty`))
}

// getRuntimeProfile is the lookup assertDestroyed runs for multica_runtime_profile.
func getRuntimeProfile(ctx context.Context, c *client.Client, id string) error {
	_, err := c.RuntimeProfiles.Get(ctx, client.RuntimeProfileID(id))
	return err
}

func TestAccRuntimeProfile_Query_FindsRuntimeProfile(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("profile-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: runtimeProfileMachine + fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = data.multica_runtime.machine.daemon_id
}
`, name),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_runtime_profile", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_runtime_profile", idOf(&id))...)
	assertDestroyed(t, created, "multica_runtime_profile", getRuntimeProfile)
}
