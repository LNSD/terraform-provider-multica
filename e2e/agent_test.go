//go:build e2e

package e2e

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

// agentNameOnlyConfig declares an agent that sets only its name and runtime,
// so every other attribute is unmanaged.
func agentNameOnlyConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = %q
  runtime_id = %q
}
`, name, os.Getenv(e2eRuntimeEnv))
}

// editAgentInMultica changes, through the CLI, every attribute the
// configuration leaves unset, as a user would in the UI.
func editAgentInMultica(t *testing.T, cli *multicacli.CLI) resource.TestCheckFunc {
	t.Helper()
	return func(state *terraform.State) error {
		id := state.RootModule().Resources["multica_agent.test"].Primary.ID
		ctx := context.Background()
		_, err := cli.AgentUpdate(ctx, id,
			"--description", "set in the UI",
			"--instructions", "prompt set in the UI",
			"--model", "claude-opus-4-1",
			"--thinking-level", "high",
		)
		if err != nil {
			return err
		}
		picture, err := base64.StdEncoding.DecodeString(blackPixelPNG)
		if err != nil {
			return err
		}
		file := filepath.Join(t.TempDir(), "avatar.png")
		if err := os.WriteFile(file, picture, 0o600); err != nil {
			return err
		}
		_, err = cli.AgentAvatar(ctx, id, file)
		return err
	}
}

// expectAgentEditsKept expects the server to keep what editAgentInMultica set.
func expectAgentEditsKept(agent multicacli.Agent) []testlib.Field {
	avatar := testlib.Optional(agent.AvatarURL)
	if avatar != "" && !strings.HasPrefix(avatar, "emoji:") {
		avatar = "uploaded"
	}
	return []testlib.Field{
		{Name: "name", Got: agent.Name, Want: "e2e-agent-renamed"},
		{Name: "description", Got: agent.Description, Want: "set in the UI"},
		{Name: "instructions", Got: agent.Instructions, Want: "prompt set in the UI"},
		{Name: "model", Got: agent.Model, Want: "claude-opus-4-1"},
		{Name: "thinking_level", Got: agent.ThinkingLevel, Want: "high"},
		{Name: "avatar_url", Got: avatar, Want: "uploaded"},
	}
}

func TestAgent_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: agentNameOnlyConfig("e2e-agent"),
			Check:  editAgentInMultica(t, cli),
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config: agentNameOnlyConfig("e2e-agent-renamed"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_agent.test", plancheck.ResourceActionUpdate),
				},
			},
			Check: testlib.CheckServerState("multica_agent.test", cli.AgentGet, expectAgentEditsKept),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
