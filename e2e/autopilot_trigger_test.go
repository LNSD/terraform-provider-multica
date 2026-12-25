//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
  title         = "e2e-autopilot"
  assignee_type = "agent"
  assignee_id   = multica_agent.test.id
}

resource "multica_autopilot_trigger" "test" {
  autopilot_id = multica_autopilot.test.id
  %s
}
`, os.Getenv(e2eRuntimeEnv), trigger)
}

// triggerSnapshot records, at the step it is in, the trigger in state as
// the server holds it, read through its autopilot.
type triggerSnapshot struct {
	autopilotID string
	trigger     *testlib.Snapshot[multicacli.AutopilotTrigger]
}

func newTriggerSnapshot(step string) *triggerSnapshot {
	return &triggerSnapshot{trigger: testlib.NewSnapshot[multicacli.AutopilotTrigger](step)}
}

// Record captures the trigger's autopilot and reads the trigger through it.
func (s *triggerSnapshot) Record(cli *multicacli.CLI) []statecheck.StateCheck {
	get := func(ctx context.Context, id string) (multicacli.AutopilotTrigger, error) {
		return cli.AutopilotTriggerGet(ctx, s.autopilotID, id)
	}
	return []statecheck.StateCheck{
		testlib.CaptureAttribute("multica_autopilot_trigger.test", "autopilot_id", &s.autopilotID),
		s.trigger.Record("multica_autopilot_trigger.test", get),
	}
}

// Check compares the fields expect lists from the recorded trigger.
func (s *triggerSnapshot) Check(t *testing.T, expect func(multicacli.AutopilotTrigger) []testlib.Field) {
	t.Helper()
	s.trigger.Check(t, expect)
}

// expectSecretHint expects the server to show want, the secret's last 4
// characters, which is all it shows of it.
func expectSecretHint(want string) func(multicacli.AutopilotTrigger) []testlib.Field {
	return func(trigger multicacli.AutopilotTrigger) []testlib.Field {
		return []testlib.Field{{Name: "signing_secret_hint", Got: testlib.Optional(trigger.SigningSecretHint), Want: want}}
	}
}

// signedTriggerConfig declares a webhook trigger with a write-only signing
// secret.
func signedTriggerConfig(secret string, version int) string {
	return autopilotTriggerConfig(fmt.Sprintf(`
  kind                      = "webhook"
  provider_name             = "github"
  signing_secret_wo         = %q
  signing_secret_wo_version = %d`, secret, version))
}

func TestAutopilotTrigger_ScheduleThenWebhook_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	schedule := newTriggerSnapshot("schedule")
	webhook := newTriggerSnapshot("webhook")
	secretSet := newTriggerSnapshot("secret set")
	secretChanged := newTriggerSnapshot("secret changed, same version")
	versionBumped := newTriggerSnapshot("version bumped")
	steps := []resource.TestStep{
		{
			Config: autopilotTriggerConfig(`
  kind            = "schedule"
  cron_expression = "0 9 * * 1-5"
  timezone        = "Europe/Madrid"
  label           = "mornings"
  enabled         = false`),
			ConfigStateChecks: schedule.Record(cli),
		},
		{
			// A new kind replaces the trigger.
			Config: autopilotTriggerConfig(`
  kind          = "webhook"
  provider_name = "github"`),
			ConfigStateChecks: webhook.Record(cli),
		},
		// The signing secret is set in place, then sent again only on a
		// version bump.
		{Config: signedTriggerConfig("e2e-signing-secret-AAAA", 1), ConfigStateChecks: secretSet.Record(cli)},
		{Config: signedTriggerConfig("e2e-signing-secret-BBBB", 1), ConfigStateChecks: secretChanged.Record(cli)},
		{Config: signedTriggerConfig("e2e-signing-secret-BBBB", 2), ConfigStateChecks: versionBumped.Record(cli)},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the CLI reads a trigger only through its
	// autopilot, which destroy deletes too.
	schedule.Check(t, func(trigger multicacli.AutopilotTrigger) []testlib.Field {
		return []testlib.Field{
			{Name: "kind", Got: trigger.Kind, Want: "schedule"},
			{Name: "enabled", Got: fmt.Sprint(trigger.Enabled), Want: "false"},
			{Name: "cron_expression", Got: testlib.Optional(trigger.CronExpression), Want: "0 9 * * 1-5"},
			{Name: "timezone", Got: testlib.Optional(trigger.Timezone), Want: "Europe/Madrid"},
			{Name: "label", Got: testlib.Optional(trigger.Label), Want: "mornings"},
		}
	})
	webhook.Check(t, func(trigger multicacli.AutopilotTrigger) []testlib.Field {
		return []testlib.Field{
			{Name: "kind", Got: trigger.Kind, Want: "webhook"},
			{Name: "enabled", Got: fmt.Sprint(trigger.Enabled), Want: "true"},
			{Name: "provider", Got: testlib.Optional(trigger.Provider), Want: "github"},
		}
	})
	secretSet.Check(t, expectSecretHint("AAAA"))
	secretChanged.Check(t, expectSecretHint("AAAA"))
	versionBumped.Check(t, expectSecretHint("BBBB"))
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
  title         = "e2e-autopilot-trigger-ui"
  assignee_type = "agent"
  assignee_id   = multica_agent.test.id
}

resource "multica_autopilot_trigger" "test" {
  autopilot_id    = multica_autopilot.test.id
  kind            = "schedule"
  cron_expression = %q
}
`, os.Getenv(e2eRuntimeEnv), cron)
}

// editAutopilotTriggerInMultica disables the trigger *id of the autopilot
// *autopilotID and changes its label and time zone through the CLI, as a
// user would in the UI.
func editAutopilotTriggerInMultica(t *testing.T, cli *multicacli.CLI, autopilotID, id *string) func() {
	t.Helper()
	return func() {
		err := cli.AutopilotTriggerUpdate(t.Context(), *autopilotID, *id,
			"--enabled=false", "--label", "set in the UI", "--timezone", "Europe/Madrid")
		if err != nil {
			t.Fatalf("editing the trigger in Multica: %v", err)
		}
	}
}

func TestAutopilotTrigger_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var autopilotID, id string
	reapplying := multicatest.NewPlan("reapplying")
	rescheduling := multicatest.NewPlan("rescheduling")
	rescheduled := newTriggerSnapshot("rescheduled")
	steps := []resource.TestStep{
		{
			Config: scheduleTriggerConfig("0 9 * * 1-5"),
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureID("multica_autopilot_trigger.test", &id),
				testlib.CaptureAttribute("multica_autopilot_trigger.test", "autopilot_id", &autopilotID),
			},
		},
		{
			// The edits are not drift: the attributes are unmanaged.
			PreConfig:        editAutopilotTriggerInMultica(t, cli, &autopilotID, &id),
			Config:           scheduleTriggerConfig("0 9 * * 1-5"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{reapplying.Record()}},
		},
		{
			// A new cron expression is an update in place, which must not
			// send the attributes the configuration leaves unset.
			Config:            scheduleTriggerConfig("30 8 * * *"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{rescheduling.Record()}},
			ConfigStateChecks: rescheduled.Record(cli),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the CLI reads a trigger only through its
	// autopilot, which destroy deletes too.
	reapplying.Check(t, plancheck.ExpectEmptyPlan())
	rescheduling.Check(t, expectUpdateInPlace("multica_autopilot_trigger.test")...)
	rescheduled.Check(t, func(trigger multicacli.AutopilotTrigger) []testlib.Field {
		return []testlib.Field{
			{Name: "cron_expression", Got: testlib.Optional(trigger.CronExpression), Want: "30 8 * * *"},
			{Name: "enabled", Got: fmt.Sprint(trigger.Enabled), Want: "false"},
			{Name: "label", Got: testlib.Optional(trigger.Label), Want: "set in the UI"},
			{Name: "timezone", Got: testlib.Optional(trigger.Timezone), Want: "Europe/Madrid"},
		}
	})
}
