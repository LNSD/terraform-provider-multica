package resources_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/provider"
)

// envRuntimeID names the runtime the acceptance tests create agents on.
const envRuntimeID = "MULTICA_TEST_RUNTIME_ID"

// testProviderFactories serves the provider in-process to the test framework.
var testProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"multica": providerserver.NewProtocol6WithError(provider.New("test")()),
}

// requireAcceptanceEnv skips the test unless the variables it needs are set.
// TF_ACC itself is checked by resource.Test.
func requireAcceptanceEnv(t *testing.T) string {
	t.Helper()
	requireServerEnv(t)
	if os.Getenv(envRuntimeID) == "" && os.Getenv("TF_ACC") != "" {
		t.Fatalf("%s must be set for acceptance tests", envRuntimeID)
	}
	return os.Getenv(envRuntimeID)
}

// requireServerEnv is requireAcceptanceEnv for a test that needs no runtime.
func requireServerEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"MULTICA_SERVER_URL", "MULTICA_TOKEN", "MULTICA_WORKSPACE"} {
		if os.Getenv(name) == "" && os.Getenv("TF_ACC") != "" {
			t.Fatalf("%s must be set for acceptance tests", name)
		}
	}
}

// agentFixture holds the attributes the acceptance steps vary.
type agentFixture struct {
	runtimeID  string
	name       string
	visibility string
	envValue   string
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

  max_concurrent_tasks = 2

  custom_env = {
    TEST_VALUE = %q
  }

  mcp_config = jsonencode({ mcpServers = {} })
}
`, f.name, avatarLine, f.runtimeID, f.visibility, f.envValue)
}

func TestAccAgent_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-agent-%d", os.Getpid())
	// Each step's Check holds that step's expectations.
	steps := []resource.TestStep{
		{
			Config: agentConfig(agentFixture{
				runtimeID:  runtimeID,
				name:       name,
				visibility: "private",
				envValue:   "one",
			}),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("name"), knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("max_concurrent_tasks"), knownvalue.Int64Exact(2)),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("custom_env").AtMapKey("TEST_VALUE"), knownvalue.StringExact("one")),
				// Multica gives the agent a random emoji, which is the default.
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("avatar_url"), knownvalue.Null()),
			},
		},
		{
			Config: agentConfig(agentFixture{
				runtimeID:  runtimeID,
				name:       name + "-renamed",
				visibility: "workspace",
				envValue:   "two",
				avatarURL:  "https://example.com/two.png",
			}),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-renamed")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("visibility"), knownvalue.StringExact("workspace")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("custom_env").AtMapKey("TEST_VALUE"), knownvalue.StringExact("two")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("avatar_url"), knownvalue.StringExact("https://example.com/two.png")),
			},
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
			}),
			ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("avatar_url"), knownvalue.Null())},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives an agent and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccAgent_ToggleDeletionProtection_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-agent-protected-%d", os.Getpid())
	config := func(protected bool) string {
		return fmt.Sprintf(`
resource "multica_agent" "test" {
  name                = %q
  runtime_id          = %q
  deletion_protection = %t
}
`, name, runtimeID, protected)
	}
	protection := func(want bool) []statecheck.StateCheck {
		return []statecheck.StateCheck{
			statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("deletion_protection"), knownvalue.Bool(want)),
		}
	}

	//* When
	// Agent Update saves the state it built itself, not the plan, so both
	// transitions on an existing agent are checked.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: config(false), ConfigStateChecks: protection(false)},
			{Config: config(true), ConfigStateChecks: protection(true)},
			{Config: config(false), ConfigStateChecks: protection(false)},
		},
	})

	//* Then
	// resource.Test has failed t on an inconsistent result or a state mismatch.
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
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-agent-wo-%d", os.Getpid())
	steps := []resource.TestStep{}
	for version, secret := range []string{"wo-secret-one", "wo-secret-two"} {
		steps = append(steps, resource.TestStep{
			Config: agentWriteOnlyConfig(runtimeID, name, secret, version+1),
			Check: resource.ComposeAggregateTestCheckFunc(
				checkNotInState("multica_agent.test", secret),
				checkAgentSecrets(t, secret),
			),
		})
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's checks, and its post-apply plan was
	// empty, so reading the agent back shows no drift.
}

// checkAgentSecrets fails unless the agent on the server holds secret in its
// env and its MCP configuration.
func checkAgentSecrets(t *testing.T, secret string) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		multicaClient, err := acceptanceClient()
		if err != nil {
			return err
		}
		id := client.AgentID(s.RootModule().Resources["multica_agent.test"].Primary.ID)
		env, err := multicaClient.Agents.GetEnv(t.Context(), id)
		if err != nil {
			return err
		}
		if env["TEST_VALUE"] != secret {
			return fmt.Errorf("server env TEST_VALUE does not hold the configured secret")
		}
		agent, err := multicaClient.Agents.Get(t.Context(), id)
		if err != nil {
			return err
		}
		if !strings.Contains(string(agent.McpConfig), secret) {
			return fmt.Errorf("server mcp_config does not hold the configured secret")
		}
		return nil
	}
}

func TestAccAgent_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-agent-query-%d", os.Getpid())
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
		queryFinds("multica_agent", idOf(&keptID), idOf(&archivedID)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: queryVersionChecks,
		// No CheckDestroy: the API archives an agent and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
