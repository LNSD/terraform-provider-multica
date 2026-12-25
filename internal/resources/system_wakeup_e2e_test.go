package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func systemWakeupConfig(enabled bool, instruction string) string {
	return fmt.Sprintf(`
resource "multica_system_wakeup" "test" {
  rule        = "child_done"
  enabled     = %t
  instruction = %q
}
`, enabled, instruction)
}

// readSystemWakeup reads the child_done default from Multica.
func readSystemWakeup(ctx context.Context, _ *tfjson.State) (*client.SystemWakeup, error) {
	multicaClient, err := acceptanceClient()
	if err != nil {
		return nil, err
	}
	return multicaClient.SystemWakeups.Get(ctx, client.SystemWakeupRuleChildDone)
}

// assertSystemWakeup fails t unless the recorded rule is the child_done
// default given.
func assertSystemWakeup(t *testing.T, recorded *multicatest.Snapshot[*client.SystemWakeup], enabled bool, instruction string) {
	t.Helper()
	rule, ok := recorded.Object(t)
	if ok && (rule.Enabled != enabled || rule.Instruction != instruction) {
		t.Errorf("%s: child_done is enabled=%t instruction=%q, want enabled=%t instruction=%q", recorded.Step(), rule.Enabled, rule.Instruction, enabled, instruction)
	}
}

// The test changes the workspace's child_done default and leaves it as
// Multica ships it, so run it only against a disposable workspace.
func TestAccSystemWakeup_AdoptChangeImportForget_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	const resourceName = "multica_system_wakeup.test"
	importID := os.Getenv(multicatest.EnvWorkspace) + "/child_done"
	var failed multicatest.Errors
	adopted := multicatest.NewState("adopted")
	adoptedStored := multicatest.NewSnapshot[*client.SystemWakeup]("adopted")
	reapplying := multicatest.NewPlan("reapplying")
	restoring := multicatest.NewPlan("restoring")
	restoredStored := multicatest.NewSnapshot[*client.SystemWakeup]("restored")
	steps := []resource.TestStep{
		{
			// Multica trims the instruction, so surrounding whitespace fails the plan.
			Config:   systemWakeupConfig(true, "Advance the next stage.\n"),
			PlanOnly: true,
		},
		{
			// The rule as Multica ships it differs, so create refuses to replace it.
			Config: systemWakeupConfig(false, "Advance the next stage."),
		},
		{
			// The rule as Multica ships it: create adopts it.
			Config:            systemWakeupConfig(true, ""),
			ConfigStateChecks: []statecheck.StateCheck{adopted.Record()},
		},
		{
			Config:            systemWakeupConfig(false, "Advance the next stage."),
			ConfigStateChecks: []statecheck.StateCheck{adoptedStored.Record(readSystemWakeup)},
		},
		{
			Config:           systemWakeupConfig(false, "Advance the next stage."),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{reapplying.Record()}},
		},
		{
			ResourceName:                         resourceName,
			ImportState:                          true,
			ImportStateId:                        importID,
			ImportStateVerify:                    true,
			ImportStateVerifyIdentifierAttribute: "rule",
		},
		{ResourceName: resourceName, ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// Back to what Multica ships: on, with the built-in instruction.
			Config:            systemWakeupConfig(true, ""),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{restoring.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{restoredStored.Record(readSystemWakeup)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`Invalid system wakeup instruction`), regexp.MustCompile(`System wakeup differs from the configuration`))
	assertSystemWakeup(t, adoptedStored, false, "Advance the next stage.")
	adopted.Check(t,
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("workspace_id"), knownvalue.StringExact(os.Getenv(multicatest.EnvWorkspace))),
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("builtin_instruction"), knownvalue.NotNull()),
	)
	reapplying.Check(t, plancheck.ExpectEmptyPlan())
	restoring.Check(t, plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate))
	assertSystemWakeup(t, restoredStored, true, "")
	// Destroy changes nothing.
	rule, err := readSystemWakeup(t.Context(), nil)
	if err != nil {
		t.Errorf("after destroy: reading child_done: %v", err)
	} else if !rule.Enabled || rule.Instruction != "" {
		t.Errorf("after destroy: child_done is enabled=%t instruction=%q, want enabled=true instruction=\"\"", rule.Enabled, rule.Instruction)
	}
}
