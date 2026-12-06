package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_runtime_profile.test", "id"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "daemon_id", "acceptance"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "protocol_family", "claude"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "enabled", "true"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "description", ""),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "fixed_args.#", "0"),
			),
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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "display_name", name+"-renamed"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "command_name", "claude-wrapper"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "description", "terraform acceptance test"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "fixed_args.#", "2"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "fixed_args.1", "--model=sonnet"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "enabled", "false"),
			),
		},
		{
			ResourceName:      "multica_runtime_profile.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			// Removing the optional attributes resets them.
			Config: runtimeProfileMachine + fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = data.multica_runtime.machine.daemon_id
}
`, name),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "description", ""),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "fixed_args.#", "0"),
				resource.TestCheckResourceAttr("multica_runtime_profile.test", "enabled", "true"),
			),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkRuntimeProfilesDestroyed,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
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
			Check: func(s *terraform.State) error {
				firstID = s.RootModule().Resources["multica_runtime_profile.test"].Primary.ID
				return nil
			},
		},
		{
			PreConfig: func() {
				err := runtimeProfilesClient(t).Delete(context.Background(), client.RuntimeProfileID(firstID))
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

// checkRuntimeProfilesDestroyed fails unless every profile in s is gone from
// Multica.
func checkRuntimeProfilesDestroyed(s *terraform.State) error {
	multicaClient, err := client.New(client.Config{
		ServerURL:   os.Getenv("MULTICA_SERVER_URL"),
		Token:       os.Getenv("MULTICA_TOKEN"),
		WorkspaceID: client.WorkspaceID(os.Getenv("MULTICA_WORKSPACE")),
	})
	if err != nil {
		return err
	}
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "multica_runtime_profile" {
			continue
		}
		_, err := multicaClient.RuntimeProfiles.Get(context.Background(), client.RuntimeProfileID(rs.Primary.ID))
		if !client.IsNotFound(err) {
			return fmt.Errorf("runtime profile %s still exists (err = %v)", rs.Primary.ID, err)
		}
	}
	return nil
}
