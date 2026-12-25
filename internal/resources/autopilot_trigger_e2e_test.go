package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	title := testName("autopilot-trigger")
	address := "multica_autopilot_trigger.test"
	created := multicatest.NewState("created")
	unsetting := multicatest.NewPlan("unsetting")
	unset := multicatest.NewState("unset")
	cleared := multicatest.NewState("cleared")
	steps := []resource.TestStep{
		{
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind            = "schedule"
  cron_expression = "0 9 * * 1-5"
  timezone        = "Europe/Madrid"
  label           = "mornings"
  enabled         = false`),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{
			// Removing enabled, label and timezone leaves them unmanaged:
			// the server keeps them.
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind            = "schedule"
  cron_expression = "30 8 * * *"`),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{unsetting.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{unset.Record()},
		},
		{
			// "" clears a label or time zone; the plan after it is empty.
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind            = "schedule"
  cron_expression = "30 8 * * *"
  timezone        = ""
  label           = ""
  enabled         = true`),
			ConfigStateChecks: []statecheck.StateCheck{cleared.Record()},
		},
		{
			ResourceName:      address,
			ImportState:       true,
			ImportStateIdFunc: importID(address, "autopilot_id", "id"),
			ImportStateVerify: true,
		},
		{ResourceName: address, ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("enabled"), knownvalue.Bool(false)),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("timezone"), knownvalue.StringExact("Europe/Madrid")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("provider_name"), knownvalue.Null()),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("webhook_path"), knownvalue.Null()),
	)
	unsetting.Check(t, plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate))
	unset.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("cron_expression"), knownvalue.StringExact("30 8 * * *")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("enabled"), knownvalue.Bool(false)),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("timezone"), knownvalue.StringExact("Europe/Madrid")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("label"), knownvalue.StringExact("mornings")),
	)
	cleared.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("timezone"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("label"), knownvalue.StringExact("")),
	)
	assertDestroyed(t, cleared, "multica_autopilot_trigger", getAutopilotTrigger)
}

func TestAccAutopilotTrigger_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := testName("autopilot-trigger-deleted")
	config := autopilotTriggerConfig(runtimeID, title, `
  kind            = "schedule"
  cron_expression = "0 9 * * 1-5"`)
	vanished := newRecreation("multica_autopilot_trigger.test")
	steps := vanished.steps(t, config,
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Autopilots.DeleteTrigger(ctx, client.AutopilotID(attribute("autopilot_id")), client.AutopilotTriggerID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_autopilot_trigger", getAutopilotTrigger)
}

func TestAccAutopilotTrigger_Webhook_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := testName("autopilot-webhook")
	address := "multica_autopilot_trigger.test"
	filters := tfjsonpath.New("event_filters")
	var failed multicatest.Errors
	created := multicatest.NewState("created")
	unsetting := multicatest.NewPlan("unsetting")
	emptied := multicatest.NewState("emptied")
	steps := []resource.TestStep{
		// Schedule attributes on a webhook trigger fail the plan.
		{
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind     = "webhook"
  timezone = "UTC"`),
			PlanOnly: true,
		},
		{
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind          = "webhook"
  provider_name = "github"
  event_filters = [{ event = "pull_request", actions = ["opened"] }]`),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{
			// Unset filters are left alone on the server.
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind          = "webhook"
  provider_name = "github"`),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{unsetting.Record()}},
		},
		{
			// [] removes them.
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind          = "webhook"
  provider_name = "github"
  event_filters = []`),
			ConfigStateChecks: []statecheck.StateCheck{emptied.Record()},
		},
		{
			ResourceName:      address,
			ImportState:       true,
			ImportStateIdFunc: importID(address, "autopilot_id", "id"),
			ImportStateVerify: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`only applies to a schedule trigger`))
	created.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("provider_name"), knownvalue.StringExact("github")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("webhook_path"), knownvalue.StringRegexp(regexp.MustCompile(`^/`))),
		statecheck.ExpectKnownValue(address, filters.AtSliceIndex(0).AtMapKey("event"), knownvalue.StringExact("pull_request")),
	)
	unsetting.Check(t, plancheck.ExpectEmptyPlan())
	emptied.Check(t, statecheck.ExpectKnownValue(address, filters, knownvalue.ListSizeExact(0)))
	assertDestroyed(t, emptied, "multica_autopilot_trigger", getAutopilotTrigger)
}

func TestAccAutopilotTrigger_SigningSecret_ReachesServerNotState(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := testName("autopilot-secret")
	address := "multica_autopilot_trigger.test"
	webhook := func(secret string, version int) string {
		return autopilotTriggerConfig(runtimeID, title, fmt.Sprintf(`
  kind                      = "webhook"
  provider_name             = "github"
  signing_secret_wo         = %q
  signing_secret_wo_version = %d`, secret, version))
	}
	var failed multicatest.Errors
	created := multicatest.NewState("created")
	rotating := multicatest.NewPlan("rotating")
	rotated := multicatest.NewState("rotated")
	steps := []resource.TestStep{
		// A schedule trigger has no signing secret.
		{
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind                      = "schedule"
  cron_expression           = "0 9 * * *"
  signing_secret_wo         = "acc-signing-secret-0000"
  signing_secret_wo_version = 1`),
			PlanOnly: true,
		},
		// The server would refuse a short one.
		{Config: webhook("too-short", 1), PlanOnly: true},
		// Set on create.
		{Config: webhook("acc-signing-secret-1111", 1), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		// A version bump sends it again, in place.
		{
			Config:            webhook("acc-signing-secret-2222", 2),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{rotating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{rotated.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// The e2e suite checks the secret on the server.
	failed.Match(t, regexp.MustCompile(`only applies to a webhook trigger`), regexp.MustCompile(`at least 16 characters`))
	created.Check(t, expectNotInState{address, "acc-signing-secret-1111"})
	rotating.Check(t, plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate))
	rotated.Check(t,
		expectNotInState{address, "acc-signing-secret-2222"},
		statecheck.ExpectKnownValue(address, tfjsonpath.New("signing_secret_wo_version"), knownvalue.Int64Exact(2)),
	)
	assertDestroyed(t, rotated, "multica_autopilot_trigger", getAutopilotTrigger)
}

// getAutopilotTrigger is the lookup assertDestroyed runs for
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

func TestAccAutopilotTrigger_Query_FindsAutopilotTrigger(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := testName("autopilot-trigger-query")
	var autopilotID, id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: autopilotTriggerConfig(runtimeID, title, `
  kind            = "schedule"
  cron_expression = "0 9 * * *"`),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_autopilot_trigger.test", tfjsonpath.New("autopilot_id"), captureString{into: &autopilotID}),
				statecheck.ExpectKnownValue("multica_autopilot_trigger.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_autopilot_trigger", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_autopilot_trigger", map[string]knownvalue.Check{
		"autopilot_id": expectCaptured{from: &autopilotID},
		"id":           expectCaptured{from: &id},
	})...)
	assertDestroyed(t, created, "multica_autopilot_trigger", getAutopilotTrigger)
}
