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
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func autopilotTriggerConfig(runtimeID, title, trigger string) string {
	return autopilotConfig(runtimeID, title, "") + fmt.Sprintf(`
resource "multica_autopilot_trigger" "test" {
  autopilot_id = multica_autopilot.test.id
  %s
}
`, trigger)
}

func TestAccAutopilotTrigger_Schedule_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := fmt.Sprintf("tf-acc-autopilot-trigger-%d", os.Getpid())
	address := "multica_autopilot_trigger.test"
	steps := []resource.TestStep{
		{
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind            = "schedule"
  cron_expression = "0 9 * * 1-5"
  timezone        = "Europe/Madrid"
  label           = "mornings"
  enabled         = false`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("enabled"), knownvalue.Bool(false)),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("timezone"), knownvalue.StringExact("Europe/Madrid")),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("provider_name"), knownvalue.Null()),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("webhook_path"), knownvalue.Null()),
			},
		},
		{
			// Removing enabled, label and timezone leaves them unmanaged:
			// the server keeps them.
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind            = "schedule"
  cron_expression = "30 8 * * *"`),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("cron_expression"), knownvalue.StringExact("30 8 * * *")),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("enabled"), knownvalue.Bool(false)),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("timezone"), knownvalue.StringExact("Europe/Madrid")),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("label"), knownvalue.StringExact("mornings")),
			},
		},
		{
			// "" clears a label or time zone; the plan after it is empty.
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind            = "schedule"
  cron_expression = "30 8 * * *"
  timezone        = ""
  label           = ""
  enabled         = true`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("timezone"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("label"), knownvalue.StringExact("")),
			},
		},
		{
			ResourceName:      address,
			ImportState:       true,
			ImportStateIdFunc: autopilotTriggerImportID(address),
			ImportStateVerify: true,
		},
		{
			ResourceName:    address,
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_autopilot_trigger", getAutopilotTrigger),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccAutopilotTrigger_Webhook_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := fmt.Sprintf("tf-acc-autopilot-webhook-%d", os.Getpid())
	address := "multica_autopilot_trigger.test"
	filters := tfjsonpath.New("event_filters")
	steps := []resource.TestStep{
		// Schedule attributes on a webhook trigger fail the plan.
		{
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind     = "webhook"
  timezone = "UTC"`),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`only applies to a schedule trigger`),
		},
		{
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind          = "webhook"
  provider_name = "github"
  event_filters = [{ event = "pull_request", actions = ["opened"] }]`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("provider_name"), knownvalue.StringExact("github")),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("webhook_path"), knownvalue.StringRegexp(regexp.MustCompile(`^/`))),
				statecheck.ExpectKnownValue(address, filters.AtSliceIndex(0).AtMapKey("event"), knownvalue.StringExact("pull_request")),
			},
		},
		{
			// Unset filters are left alone on the server.
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind          = "webhook"
  provider_name = "github"`),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		},
		{
			// [] removes them.
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind          = "webhook"
  provider_name = "github"
  event_filters = []`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, filters, knownvalue.ListSizeExact(0)),
			},
		},
		{
			ResourceName:      address,
			ImportState:       true,
			ImportStateIdFunc: autopilotTriggerImportID(address),
			ImportStateVerify: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_autopilot_trigger", getAutopilotTrigger),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccAutopilotTrigger_SigningSecret_ReachesServerNotState(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := fmt.Sprintf("tf-acc-autopilot-secret-%d", os.Getpid())
	address := "multica_autopilot_trigger.test"
	webhook := func(secret string, version int) string {
		return autopilotTriggerConfig(runtimeID, title, fmt.Sprintf(`
  kind                      = "webhook"
  provider_name             = "github"
  signing_secret_wo         = %q
  signing_secret_wo_version = %d`, secret, version))
	}
	steps := []resource.TestStep{
		// A schedule trigger has no signing secret.
		{
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind                      = "schedule"
  cron_expression           = "0 9 * * *"
  signing_secret_wo         = "acc-signing-secret-0000"
  signing_secret_wo_version = 1`),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`only applies to a webhook trigger`),
		},
		// The server would refuse a short one.
		{
			Config:      webhook("too-short", 1),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`at least 16 characters`),
		},
		// Set on create.
		{
			Config: webhook("acc-signing-secret-1111", 1),
			Check:  checkNotInState(address, "acc-signing-secret-1111"),
		},
		// A version bump sends it again, in place.
		{
			Config: webhook("acc-signing-secret-2222", 2),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
			},
			Check: checkNotInState(address, "acc-signing-secret-2222"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("signing_secret_wo_version"), knownvalue.Int64Exact(2)),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkDestroyed(t, "multica_autopilot_trigger", getAutopilotTrigger),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's checks, and its post-apply plan was
	// empty, so reading the trigger back shows no drift. The e2e suite checks
	// the secret on the server.
}

// autopilotTriggerImportID returns the <autopilot_id>/<id> import ID of the
// trigger at address.
func autopilotTriggerImportID(address string) resource.ImportStateIdFunc {
	return func(state *terraform.State) (string, error) {
		found, ok := state.RootModule().Resources[address]
		if !ok {
			return "", fmt.Errorf("%s is not in state", address)
		}
		return found.Primary.Attributes["autopilot_id"] + "/" + found.Primary.ID, nil
	}
}

// getAutopilotTrigger is the lookup checkDestroyed runs for
// multica_autopilot_trigger.
func getAutopilotTrigger(ctx context.Context, c *client.Client, id string) error {
	autopilots, err := c.Autopilots.List(ctx)
	if err != nil {
		return err
	}
	for _, autopilot := range autopilots {
		triggers, err := c.Autopilots.ListTriggers(ctx, autopilot.ID)
		if err != nil {
			return err
		}
		for _, found := range triggers {
			if string(found.ID) == id {
				return nil
			}
		}
	}
	return &client.APIError{StatusCode: 404}
}
