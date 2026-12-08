package resources_test

import (
	"context"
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
	requireServerEnv(t)
	name := fmt.Sprintf("tf-acc-profile-%d", os.Getpid())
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
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("daemon_id"), knownvalue.StringExact("acceptance")),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("protocol_family"), knownvalue.StringExact("claude")),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("enabled"), knownvalue.Bool(true)),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListSizeExact(0)),
			},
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
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_runtime_profile.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("display_name"), knownvalue.StringExact(name+"-renamed")),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("command_name"), knownvalue.StringExact("claude-wrapper")),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListSizeExact(2)),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args").AtSliceIndex(1), knownvalue.StringExact("--model=sonnet")),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("enabled"), knownvalue.Bool(false)),
			},
		},
		{
			ResourceName:      "multica_runtime_profile.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_runtime_profile.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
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
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListSizeExact(2)),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("enabled"), knownvalue.Bool(false)),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_runtime_profile", getRuntimeProfile),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and CheckDestroy, and failed t
	// on a mismatch.
}

func TestAccRuntimeProfile_UnsetEnabled_KeepsChangeMadeInMultica(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := fmt.Sprintf("tf-acc-profile-enabled-%d", os.Getpid())
	config := runtimeProfileMachine + fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = data.multica_runtime.machine.daemon_id
}
`, name)
	var id string
	steps := []resource.TestStep{
		{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("id"), captureString{into: &id}),
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("enabled"), knownvalue.Bool(true)),
			},
		},
		{
			// Disable the profile in Multica, as the UI does; an apply with
			// enabled unset keeps it disabled.
			Config: config,
			PreConfig: func() {
				disabled := false
				if _, err := runtimeProfilesClient(t).Update(t.Context(), client.RuntimeProfileID(id), client.UpdateRuntimeProfileRequest{Enabled: &disabled}); err != nil {
					t.Fatal(err)
				}
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("enabled"), knownvalue.Bool(false)),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_runtime_profile", getRuntimeProfile),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and CheckDestroy, and failed t
	// on a mismatch.
}

func TestAccRuntimeProfile_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	requireServerEnv(t)
	config := runtimeProfileMachine + fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = data.multica_runtime.machine.daemon_id
}
`, fmt.Sprintf("tf-acc-profile-deleted-%d", os.Getpid()))
	var firstID string
	steps := []resource.TestStep{
		{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("id"), captureString{&firstID}),
			},
		},
		{
			PreConfig: func() {
				err := runtimeProfilesClient(t).Delete(t.Context(), client.RuntimeProfileID(firstID))
				if err != nil {
					t.Fatalf("RuntimeProfiles.Delete() error = %v", err)
				}
			},
			Config: config,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_runtime_profile.test", plancheck.ResourceActionCreate),
				},
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_runtime_profile", getRuntimeProfile),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the deleted profile was planned for
	// creation.
}

func TestAccRuntimeProfile_EmptyCommandName_FailsAtPlan(t *testing.T) {
	//* Given
	requireServerEnv(t)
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
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`The command_name is empty`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_runtime_profile", getRuntimeProfile),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the plan was refused.
}

// runtimeProfilesClient returns a client for changes made outside Terraform.
func runtimeProfilesClient(t *testing.T) *client.RuntimeProfilesService {
	t.Helper()
	multicaClient, err := client.New(client.Config{
		ServerURL:   os.Getenv("MULTICA_SERVER_URL"),
		Token:       os.Getenv("MULTICA_TOKEN"),
		WorkspaceID: client.WorkspaceID(os.Getenv("MULTICA_WORKSPACE")),
	})
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	return multicaClient.RuntimeProfiles
}

// getRuntimeProfile is the lookup checkDestroyed runs for multica_runtime_profile.
func getRuntimeProfile(ctx context.Context, c *client.Client, id string) error {
	_, err := c.RuntimeProfiles.Get(ctx, client.RuntimeProfileID(id))
	return err
}

func TestAccRuntimeProfile_Query_FindsRuntimeProfile(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := fmt.Sprintf("tf-acc-profile-query-%d", os.Getpid())
	var id string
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
				statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryFinds("multica_runtime_profile", idOf(&id)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		CheckDestroy:             checkDestroyed(t, "multica_runtime_profile", getRuntimeProfile),
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
