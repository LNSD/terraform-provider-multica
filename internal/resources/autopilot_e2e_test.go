package resources_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func autopilotConfig(runtimeID, title, optional string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = "%[2]s-agent"
  runtime_id = %[1]q
}

resource "multica_autopilot" "test" {
  title         = %[2]q
  assignee_type = "agent"
  assignee_id   = multica_agent.test.id
  %[3]s
}
`, runtimeID, title, optional)
}

func TestAccAutopilot_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := testName("autopilot")
	created := multicatest.NewState("created")
	unmanaged := multicatest.NewState("unmanaged")
	cleared := multicatest.NewState("cleared")
	steps := []resource.TestStep{
		{
			Config: autopilotConfig(runtimeID, title, `
  description          = "terraform acceptance test"
  status               = "paused"
  execution_mode       = "run_only"
  issue_title_template = "Run {{date}}"
`),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{ResourceName: "multica_autopilot.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_autopilot.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// Removing the optional attributes leaves them unmanaged: the
			// server keeps them.
			Config:            autopilotConfig(runtimeID, title, ""),
			ConfigStateChecks: []statecheck.StateCheck{unmanaged.Record()},
		},
		{
			// "" clears a text.
			Config: autopilotConfig(runtimeID, title, `
  description          = ""
  issue_title_template = ""
`),
			ConfigStateChecks: []statecheck.StateCheck{cleared.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("status"), knownvalue.StringExact("paused")),
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("execution_mode"), knownvalue.StringExact("run_only")),
	)
	unmanaged.Check(t,
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("status"), knownvalue.StringExact("paused")),
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("issue_title_template"), knownvalue.StringExact("Run {{date}}")),
	)
	cleared.Check(t,
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("issue_title_template"), knownvalue.StringExact("")),
	)
	// No destroy assertion: the API archives an autopilot and never deletes it.
}

func TestAccAutopilot_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("autopilot-query")
	kept := fmt.Sprintf(`
resource "multica_agent" "leader" {
  name       = "%[2]s-leader"
  runtime_id = %[1]q
}

resource "multica_autopilot" "kept" {
  title         = "%[2]s-kept"
  assignee_type = "agent"
  assignee_id   = multica_agent.leader.id
}
`, runtimeID, name)
	archived := fmt.Sprintf(`
resource "multica_autopilot" "archived" {
  title         = "%[2]s-archived"
  assignee_type = "agent"
  assignee_id   = multica_agent.leader.id
}
`, runtimeID, name)
	var keptID, archivedID string
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: kept + archived,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_autopilot.kept", tfjsonpath.New("id"), captureString{into: &keptID}),
				statecheck.ExpectKnownValue("multica_autopilot.archived", tfjsonpath.New("id"), captureString{into: &archivedID}),
			},
		},
		{
			// Destroying archived archives it on the server.
			Config: kept,
		},
		queryStep("multica_autopilot", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_autopilot", idOf(&keptID), idOf(&archivedID))...)
	// No destroy assertion: the API archives an autopilot and never deletes it.
}
