package resources_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// agentFixture holds the attributes the acceptance steps vary.
type agentFixture struct {
	runtimeID  string
	name       string
	visibility string
	envValue   string
	maxTasks   int
	// avatarURL is left out of the config when empty.
	avatarURL string
}

func agentConfig(f agentFixture) string {
	avatarLine := ""
	if f.avatarURL != "" {
		avatarLine = fmt.Sprintf("avatar_url   = %q", f.avatarURL)
	}
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name         = %q
  description  = "terraform acceptance test"
  instructions = "Do nothing."
  %s
  runtime_id   = %q
  custom_args  = ["--verbose"]
  visibility   = %q

  max_concurrent_tasks = %d

  custom_env = {
    TEST_VALUE = %q
  }

  mcp_config = jsonencode({ mcpServers = {} })
}
`, f.name, avatarLine, f.runtimeID, f.visibility, f.maxTasks, f.envValue)
}

func TestAccAgent_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("agent")
	created := multicatest.NewState("created")
	updated := multicatest.NewState("updated")
	avatarRemoved := multicatest.NewState("avatar removed")
	steps := []resource.TestStep{
		{
			Config: agentConfig(agentFixture{
				runtimeID:  runtimeID,
				name:       name,
				visibility: "private",
				envValue:   "one",
				maxTasks:   2,
			}),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{
			Config: agentConfig(agentFixture{
				runtimeID:  runtimeID,
				name:       name + "-renamed",
				visibility: "workspace",
				envValue:   "two",
				maxTasks:   3,
				avatarURL:  "https://example.com/two.png",
			}),
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{
			ResourceName:      "multica_agent.test",
			ImportState:       true,
			ImportStateVerify: true,
			// The imported mcp_config is the server's re-encoding of the
			// same document, so it is not compared byte for byte. An import
			// does not read custom_env or avatar_url: each is unmanaged until
			// configured.
			ImportStateVerifyIgnore: []string{"mcp_config", "custom_env", "avatar_url"},
		},
		{
			ResourceName:    "multica_agent.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
			// An import leaves custom_env unread, so the configured
			// variables plan as new and replace the server's set.
			ExpectNonEmptyPlan: true,
		},
		{
			// Removing avatar_url stops managing it: it leaves state and the
			// server keeps the picture.
			Config: agentConfig(agentFixture{
				runtimeID:  runtimeID,
				name:       name + "-renamed",
				visibility: "workspace",
				envValue:   "two",
				maxTasks:   3,
			}),
			ConfigStateChecks: []statecheck.StateCheck{avatarRemoved.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an agent and never deletes it.
	created.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("name"), knownvalue.StringExact(name)),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("max_concurrent_tasks"), knownvalue.Int64Exact(2)),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("custom_env").AtMapKey("TEST_VALUE"), knownvalue.StringExact("one")),
		// Multica gives the agent a random emoji, which is the default.
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("avatar_url"), knownvalue.Null()),
	)
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-renamed")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("workspace")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("max_concurrent_tasks"), knownvalue.Int64Exact(3)),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("custom_env").AtMapKey("TEST_VALUE"), knownvalue.StringExact("two")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("avatar_url"), knownvalue.StringExact("https://example.com/two.png")),
	)
	avatarRemoved.Check(t, statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("avatar_url"), knownvalue.Null()))
	assertSameID(t, "multica_agent.test", created, updated, avatarRemoved)
}

func TestAccAgent_ArchivedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("agent-archived")
	vanished := newRecreation("multica_agent.test")
	steps := vanished.steps(t, agentConfig(agentFixture{runtimeID: runtimeID, name: name, visibility: "private", envValue: "one", maxTasks: 2}),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Agents.Archive(ctx, client.AgentID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an agent and never deletes it.
	vanished.assertRecreated(t)
}

func agentProtectionConfig(runtimeID, name string, protected bool) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name                = %q
  runtime_id          = %q
  deletion_protection = %t
}
`, name, runtimeID, protected)
}

func TestAccAgent_ToggleDeletionProtection_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("agent-protected")
	protection := func(want bool) statecheck.StateCheck {
		return statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("deletion_protection"), knownvalue.Bool(want))
	}
	unprotected := multicatest.NewState("unprotected")
	protected := multicatest.NewState("protected")
	unprotectedAgain := multicatest.NewState("unprotected again")
	// Agent Update saves the state it built itself, not the plan, so both
	// transitions on an existing agent are checked.
	steps := []resource.TestStep{
		{Config: agentProtectionConfig(runtimeID, name, false), ConfigStateChecks: []statecheck.StateCheck{unprotected.Record()}},
		{Config: agentProtectionConfig(runtimeID, name, true), ConfigStateChecks: []statecheck.StateCheck{protected.Record()}},
		{Config: agentProtectionConfig(runtimeID, name, false), ConfigStateChecks: []statecheck.StateCheck{unprotectedAgain.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an agent and never deletes it.
	unprotected.Check(t, protection(false))
	protected.Check(t, protection(true))
	unprotectedAgain.Check(t, protection(false))
	assertSameID(t, "multica_agent.test", unprotected, protected, unprotectedAgain)
}

func agentWriteOnlyConfig(runtimeID, name, secret string, version int) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = %[1]q
  runtime_id = %[2]q

  custom_env_wo         = { TEST_VALUE = %[3]q }
  custom_env_wo_version = %[4]d

  mcp_config_wo         = jsonencode({ mcpServers = { example = { url = "https://example.com/mcp", headers = { Authorization = %[3]q } } } })
  mcp_config_wo_version = %[4]d
}
`, name, runtimeID, secret, version)
}

func TestAccAgent_WriteOnlySecrets_ReachServerNotState(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("agent-wo")
	secrets := []string{"wo-secret-one", "wo-secret-two"}
	states := []*multicatest.State{multicatest.NewState("first secret"), multicatest.NewState("second secret")}
	servers := []*multicatest.Snapshot[agentSecrets]{multicatest.NewSnapshot[agentSecrets]("first secret"), multicatest.NewSnapshot[agentSecrets]("second secret")}
	steps := []resource.TestStep{}
	for version, secret := range secrets {
		steps = append(steps, resource.TestStep{
			Config:            agentWriteOnlyConfig(runtimeID, name, secret, version+1),
			ConfigStateChecks: []statecheck.StateCheck{states[version].Record(), servers[version].Record(readAgentSecrets)},
		})
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an agent and never deletes it.
	for i, secret := range secrets {
		states[i].Check(t, expectNotInState{"multica_agent.test", secret})
		assertAgentHoldsSecret(t, servers[i], secret)
	}
}

// agentSecrets is the env and MCP configuration an agent holds on the
// server.
type agentSecrets struct {
	envValue  string
	mcpConfig string
}

// readAgentSecrets reads the env and MCP configuration of
// multica_agent.test from Multica.
func readAgentSecrets(ctx context.Context, state *tfjson.State) (agentSecrets, error) {
	value, err := multicatest.StateID(state, "multica_agent.test")
	if err != nil {
		return agentSecrets{}, err
	}
	id := client.AgentID(value)
	multicaClient, err := acceptanceClient()
	if err != nil {
		return agentSecrets{}, err
	}
	env, err := multicaClient.Agents.GetEnv(ctx, id)
	if err != nil {
		return agentSecrets{}, err
	}
	agent, err := multicaClient.Agents.Get(ctx, id)
	if err != nil {
		return agentSecrets{}, err
	}
	return agentSecrets{envValue: env["TEST_VALUE"], mcpConfig: string(agent.McpConfig)}, nil
}

// assertAgentHoldsSecret fails t unless the recorded env and MCP
// configuration hold secret.
func assertAgentHoldsSecret(t *testing.T, server *multicatest.Snapshot[agentSecrets], secret string) {
	t.Helper()
	secrets, ok := server.Object(t)
	if !ok {
		return
	}
	if secrets.envValue != secret {
		t.Errorf("%s: server env TEST_VALUE does not hold the configured secret", server.Step())
	}
	if !strings.Contains(secrets.mcpConfig, secret) {
		t.Errorf("%s: server mcp_config does not hold the configured secret", server.Step())
	}
}

func TestAccAgent_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("agent-query")
	kept := fmt.Sprintf(`
resource "multica_agent" "kept" {
  name       = "%[2]s-kept"
  runtime_id = %[1]q
}
`, runtimeID, name)
	archived := fmt.Sprintf(`
resource "multica_agent" "archived" {
  name       = "%[2]s-archived"
  runtime_id = %[1]q
}
`, runtimeID, name)
	var keptID, archivedID string
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: kept + archived,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.kept", tfjsonpath.New("id"), captureString{into: &keptID}),
				statecheck.ExpectKnownValue("multica_agent.archived", tfjsonpath.New("id"), captureString{into: &archivedID}),
			},
		},
		{
			// Destroying archived archives it on the server.
			Config: kept,
		},
		queryStep("multica_agent", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an agent and never deletes it.
	listed.Check(t, expectFinds("multica_agent", idOf(&keptID), idOf(&archivedID))...)
}
