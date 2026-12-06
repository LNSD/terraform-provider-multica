package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_agent.test", "id"),
				resource.TestCheckResourceAttr("multica_agent.test", "name", name),
				resource.TestCheckResourceAttr("multica_agent.test", "visibility", "private"),
				resource.TestCheckResourceAttr("multica_agent.test", "max_concurrent_tasks", "2"),
				resource.TestCheckResourceAttr("multica_agent.test", "custom_env.TEST_VALUE", "one"),
				// Multica gives the agent a random emoji, which is the default.
				resource.TestCheckNoResourceAttr("multica_agent.test", "avatar_url"),
			),
		},
		{
			Config: agentConfig(agentFixture{
				runtimeID:  runtimeID,
				name:       name + "-renamed",
				visibility: "workspace",
				envValue:   "two",
				avatarURL:  "https://example.com/two.png",
			}),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_agent.test", "name", name+"-renamed"),
				resource.TestCheckResourceAttr("multica_agent.test", "visibility", "workspace"),
				resource.TestCheckResourceAttr("multica_agent.test", "custom_env.TEST_VALUE", "two"),
				resource.TestCheckResourceAttr("multica_agent.test", "avatar_url", "https://example.com/two.png"),
			),
		},
		{
			ResourceName:      "multica_agent.test",
			ImportState:       true,
			ImportStateVerify: true,
			// The imported mcp_config is the server's re-encoding of the
			// same document, so it is not compared byte for byte.
			ImportStateVerifyIgnore: []string{"mcp_config"},
		},
		{
			// Removing avatar_url restores the default avatar.
			Config: agentConfig(agentFixture{
				runtimeID:  runtimeID,
				name:       name + "-renamed",
				visibility: "workspace",
				envValue:   "two",
			}),
			Check: resource.TestCheckNoResourceAttr("multica_agent.test", "avatar_url"),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
