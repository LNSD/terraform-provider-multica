package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func autopilotConfig(runtimeID, title, optional string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = "%[2]s-agent"
  runtime_id = %[1]q
}

resource "multica_autopilot" "test" {
  title       = %[2]q
  assignee_id = multica_agent.test.id
  %[3]s
}
`, runtimeID, title, optional)
}

func TestAccAutopilot_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	title := fmt.Sprintf("tf-acc-autopilot-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: autopilotConfig(runtimeID, title, `
  description          = "terraform acceptance test"
  status               = "paused"
  execution_mode       = "run_only"
  issue_title_template = "Run {{date}}"
`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("status"), knownvalue.StringExact("paused")),
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("execution_mode"), knownvalue.StringExact("run_only")),
			},
		},
		{
			ResourceName:      "multica_autopilot.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_autopilot.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
		{
			// Removing the optional attributes leaves them unmanaged: the
			// server keeps them.
			Config: autopilotConfig(runtimeID, title, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("status"), knownvalue.StringExact("paused")),
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("issue_title_template"), knownvalue.StringExact("Run {{date}}")),
			},
		},
		{
			// "" clears a text.
			Config: autopilotConfig(runtimeID, title, `
  description          = ""
  issue_title_template = ""
`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("issue_title_template"), knownvalue.StringExact("")),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives an autopilot and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccAutopilot_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-autopilot-query-%d", os.Getpid())
	kept := fmt.Sprintf(`
resource "multica_agent" "leader" {
  name       = "%[2]s-leader"
  runtime_id = %[1]q
}

resource "multica_autopilot" "kept" {
  title       = "%[2]s-kept"
  assignee_id = multica_agent.leader.id
}
`, runtimeID, name)
	archived := fmt.Sprintf(`
resource "multica_autopilot" "archived" {
  title       = "%[2]s-archived"
  assignee_id = multica_agent.leader.id
}
`, runtimeID, name)
	var keptID, archivedID string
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
		queryFinds("multica_autopilot", idOf(&keptID), idOf(&archivedID)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: queryVersionChecks,
		// No CheckDestroy: the API archives an autopilot and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
