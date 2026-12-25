package resources_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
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
	runtimeID := multicatest.RequireRuntimeID(t)
	title := multicatest.Name("autopilot")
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
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an autopilot and never deletes it.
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
	assertSameID(t, "multica_autopilot.test", created, unmanaged, cleared)
}

func TestAccAutopilot_ArchivedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	title := multicatest.Name("autopilot-archived")
	vanished := newRecreation("multica_autopilot.test")
	steps := vanished.steps(t, autopilotConfig(runtimeID, title, ""),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Autopilots.Delete(ctx, client.AutopilotID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an autopilot and never deletes it.
	vanished.assertRecreated(t)
}

func TestAccAutopilot_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("autopilot-query")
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
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an autopilot and never deletes it.
	listed.Check(t, expectFinds("multica_autopilot", idOf(&keptID), idOf(&archivedID))...)
}

// autopilotChatTurnConfig declares two projects led by the autopilot's agent
// and an autopilot that chats in the one project names.
func autopilotChatTurnConfig(runtimeID, title, project string) string {
	return fmt.Sprintf(`
resource "multica_project" "one" {
  title         = "%[1]s-one"
  lead_agent_id = multica_agent.test.id
}

resource "multica_project" "two" {
  title         = "%[1]s-two"
  lead_agent_id = multica_agent.test.id
}
`, title) + autopilotConfig(runtimeID, title, `
  execution_mode = "chat_turn"
  project_id     = multica_project.`+project+`.id
`)
}

func TestAccAutopilot_ChatTurnMovedToAnotherProject_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	requireLeadAgentSupport(t)
	title := multicatest.Name("autopilot-chat-turn")
	created := multicatest.NewState("created")
	moved := multicatest.NewState("moved")
	steps := []resource.TestStep{
		{Config: autopilotChatTurnConfig(runtimeID, title, "one"), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{Config: autopilotChatTurnConfig(runtimeID, title, "two"), ConfigStateChecks: []statecheck.StateCheck{moved.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an autopilot and never deletes it.
	created.Check(t,
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("execution_mode"), knownvalue.StringExact("chat_turn")),
		statecheck.CompareValuePairs("multica_autopilot.test", tfjsonpath.New("project_id"), "multica_project.one", tfjsonpath.New("id"), compare.ValuesSame()),
	)
	moved.Check(t,
		statecheck.ExpectKnownValue("multica_autopilot.test", tfjsonpath.New("execution_mode"), knownvalue.StringExact("chat_turn")),
		statecheck.CompareValuePairs("multica_autopilot.test", tfjsonpath.New("project_id"), "multica_project.two", tfjsonpath.New("id"), compare.ValuesSame()),
	)
	assertSameID(t, "multica_autopilot.test", created, moved)
}
