//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

// autopilotTriggerConfig declares an autopilot with one trigger, whose
// attributes are trigger.
func autopilotTriggerConfig(trigger string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = "e2e-autopilot-agent"
  runtime_id = %q
}

resource "multica_autopilot" "test" {
  title       = "e2e-autopilot"
  assignee_id = multica_agent.test.id
}

resource "multica_autopilot_trigger" "test" {
  autopilot_id = multica_autopilot.test.id
  %s
}
`, os.Getenv(e2eRuntimeEnv), trigger)
}

// checkAutopilotTrigger checks through the CLI that the trigger in state is
// on its autopilot, with the fields expect lists.
func checkAutopilotTrigger(cli *multicacli.CLI, expect func(multicacli.AutopilotTrigger) []testlib.Field) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		attributes := state.RootModule().Resources["multica_autopilot_trigger.test"].Primary.Attributes
		get := func(ctx context.Context, id string) (multicacli.AutopilotTrigger, error) {
			triggers, err := cli.AutopilotTriggerList(ctx, attributes["autopilot_id"])
			if err != nil {
				return multicacli.AutopilotTrigger{}, err
			}
			for _, found := range triggers {
				if found.ID == id {
					return found, nil
				}
			}
			return multicacli.AutopilotTrigger{}, multicacli.ErrNotFound
		}
		return testlib.CheckServerState("multica_autopilot_trigger.test", get, expect)(state)
	}
}

func TestAutopilotTrigger_ScheduleThenWebhook_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	signed := func(secret string, version int) string {
		return autopilotTriggerConfig(fmt.Sprintf(`
  kind                      = "webhook"
  provider_name             = "github"
  signing_secret_wo         = %q
  signing_secret_wo_version = %d`, secret, version))
	}
	// The server shows only the secret's last 4 characters.
	secretHint := func(want string) resource.TestCheckFunc {
		return checkAutopilotTrigger(cli, func(trigger multicacli.AutopilotTrigger) []testlib.Field {
			return []testlib.Field{{Name: "signing_secret_hint", Got: testlib.Optional(trigger.SigningSecretHint), Want: want}}
		})
	}
	steps := []resource.TestStep{
		{
			Config: autopilotTriggerConfig(`
  kind            = "schedule"
  cron_expression = "0 9 * * 1-5"
  timezone        = "Europe/Madrid"
  label           = "mornings"
  enabled         = false`),
			Check: checkAutopilotTrigger(cli, func(trigger multicacli.AutopilotTrigger) []testlib.Field {
				return []testlib.Field{
					{Name: "kind", Got: trigger.Kind, Want: "schedule"},
					{Name: "enabled", Got: fmt.Sprint(trigger.Enabled), Want: "false"},
					{Name: "cron_expression", Got: testlib.Optional(trigger.CronExpression), Want: "0 9 * * 1-5"},
					{Name: "timezone", Got: testlib.Optional(trigger.Timezone), Want: "Europe/Madrid"},
					{Name: "label", Got: testlib.Optional(trigger.Label), Want: "mornings"},
				}
			}),
		},
		{
			// A new kind replaces the trigger.
			Config: autopilotTriggerConfig(`
  kind          = "webhook"
  provider_name = "github"`),
			Check: checkAutopilotTrigger(cli, func(trigger multicacli.AutopilotTrigger) []testlib.Field {
				return []testlib.Field{
					{Name: "kind", Got: trigger.Kind, Want: "webhook"},
					{Name: "enabled", Got: fmt.Sprint(trigger.Enabled), Want: "true"},
					{Name: "provider", Got: testlib.Optional(trigger.Provider), Want: "github"},
				}
			}),
		},
		// The signing secret is set in place, then sent again only on a
		// version bump.
		{Config: signed("e2e-signing-secret-AAAA", 1), Check: secretHint("AAAA")},
		{Config: signed("e2e-signing-secret-BBBB", 1), Check: secretHint("AAAA")},
		{Config: signed("e2e-signing-secret-BBBB", 2), Check: secretHint("BBBB")},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}

// scheduleTriggerConfig declares a schedule trigger that sets only its cron
// expression, so enabled, label and timezone are unmanaged.
func scheduleTriggerConfig(cron string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = "e2e-autopilot-trigger-ui-agent"
  runtime_id = %q
}

resource "multica_autopilot" "test" {
  title       = "e2e-autopilot-trigger-ui"
  assignee_id = multica_agent.test.id
}

resource "multica_autopilot_trigger" "test" {
  autopilot_id    = multica_autopilot.test.id
  kind            = "schedule"
  cron_expression = %q
}
`, os.Getenv(e2eRuntimeEnv), cron)
}

// editAutopilotTriggerInMultica disables the trigger and changes its label
// and time zone through the CLI, as a user would in the UI.
func editAutopilotTriggerInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		attributes := state.RootModule().Resources["multica_autopilot_trigger.test"].Primary.Attributes
		return cli.Run(context.Background(), nil, "autopilot", "trigger-update", attributes["autopilot_id"], attributes["id"],
			"--enabled=false", "--label", "set in the UI", "--timezone", "Europe/Madrid", "--output", "json")
	}
}

func TestAutopilotTrigger_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	editsKept := checkAutopilotTrigger(cli, func(trigger multicacli.AutopilotTrigger) []testlib.Field {
		return []testlib.Field{
			{Name: "cron_expression", Got: testlib.Optional(trigger.CronExpression), Want: "30 8 * * *"},
			{Name: "enabled", Got: fmt.Sprint(trigger.Enabled), Want: "false"},
			{Name: "label", Got: testlib.Optional(trigger.Label), Want: "set in the UI"},
			{Name: "timezone", Got: testlib.Optional(trigger.Timezone), Want: "Europe/Madrid"},
		}
	})
	steps := []resource.TestStep{
		{
			Config: scheduleTriggerConfig("0 9 * * 1-5"),
			Check:  editAutopilotTriggerInMultica(cli),
		},
		{
			// The edits are not drift: the attributes are unmanaged.
			Config: scheduleTriggerConfig("0 9 * * 1-5"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		},
		{
			// A new cron expression is an update in place, which must not
			// send the attributes the configuration leaves unset.
			Config: scheduleTriggerConfig("30 8 * * *"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_autopilot_trigger.test", plancheck.ResourceActionUpdate),
				},
			},
			Check: editsKept,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
