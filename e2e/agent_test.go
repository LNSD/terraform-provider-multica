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

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
// configuration leaves unset on the agent *id, as a user would in the UI.
func editAgentInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		ctx := t.Context()
		members, err := cli.WorkspaceMemberList(ctx)
		if err != nil || len(members) == 0 {
			t.Fatalf("listing the workspace's members: %d found, err = %v", len(members), err)
		}
		_, err = cli.AgentUpdate(ctx, *id,
			"--description", "set in the UI",
			"--instructions", "prompt set in the UI",
			"--model", "claude-opus-4-1",
			"--thinking-level", "high",
			"--permission-mode", "public_to",
			"--public-to-member", members[0].UserID,
		)
		if err != nil {
			t.Fatalf("editing the agent in Multica: %v", err)
		}
		picture, err := base64.StdEncoding.DecodeString(blackPixelPNG)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "avatar.png")
		if err := os.WriteFile(file, picture, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := cli.AgentAvatar(ctx, *id, file); err != nil {
			t.Fatalf("uploading the agent avatar in Multica: %v", err)
		}
	}
}

// expectAgentEditsKept expects the server to keep what editAgentInMultica set.
func expectAgentEditsKept(agent multicacli.Agent) []testlib.Field {
	avatar := testlib.Optional(agent.AvatarURL)
	if avatar != "" && !strings.HasPrefix(avatar, "emoji:") {
		avatar = "uploaded"
	}
	targets := make([]string, len(agent.InvocationTargets))
	for i, target := range agent.InvocationTargets {
		targets[i] = target.TargetType
	}
	return []testlib.Field{
		{Name: "name", Got: agent.Name, Want: "e2e-agent-renamed"},
		{Name: "description", Got: agent.Description, Want: "set in the UI"},
		{Name: "instructions", Got: agent.Instructions, Want: "prompt set in the UI"},
		{Name: "model", Got: agent.Model, Want: "claude-opus-4-1"},
		{Name: "thinking_level", Got: agent.ThinkingLevel, Want: "high"},
		{Name: "avatar_url", Got: avatar, Want: "uploaded"},
		{Name: "permission_mode", Got: agent.PermissionMode, Want: "public_to"},
		{Name: "invocation_targets", Got: fmt.Sprint(targets), Want: "[member]"},
	}
}

func TestAgent_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var id string
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.Agent]("renamed")
	steps := []resource.TestStep{
		{
			Config:            agentNameOnlyConfig("e2e-agent"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_agent.test", &id)},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:         editAgentInMultica(t, cli, &id),
			Config:            agentNameOnlyConfig("e2e-agent-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_agent.test", cli.AgentGet)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: Multica archives an agent rather than deleting it.
	renaming.Check(t, expectUpdateInPlace("multica_agent.test")...)
	renamed.Check(t, expectAgentEditsKept)
}

// agentWriteOnlyEnvConfig declares an agent whose env is set through
// custom_env_wo, or left unmanaged when env is empty.
func agentWriteOnlyEnvConfig(env string) string {
	config := fmt.Sprintf(`
resource "multica_agent" "test" {
  name       = "e2e-agent-env"
  runtime_id = %q
`, os.Getenv(e2eRuntimeEnv))
	if env != "" {
		config += fmt.Sprintf("  custom_env_wo         = %s\n  custom_env_wo_version = 1\n", env)
	}
	return config + "}\n"
}

// addVariableInMultica sets, through the CLI, a variable next to the one
// Terraform wrote on the agent *id, as a user would in the UI.
func addVariableInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		if err := cli.AgentEnvSet(t.Context(), *id, map[string]string{"FROM_TF": "tf", "FROM_UI": "ui"}); err != nil {
			t.Fatalf("setting the agent env in Multica: %v", err)
		}
	}
}

// readAgentEnv reads, through the CLI, the env of multica_agent.test.
func readAgentEnv(cli *multicacli.CLI) func(context.Context, *tfjson.State) (map[string]string, error) {
	return func(ctx context.Context, state *tfjson.State) (map[string]string, error) {
		id, err := multicatest.StateID(state, "multica_agent.test")
		if err != nil {
			return nil, err
		}
		return cli.AgentEnvGet(ctx, id)
	}
}

// expectEnvKept expects both variables addVariableInMultica set.
func expectEnvKept(env map[string]string) []testlib.Field {
	return []testlib.Field{
		{Name: "custom_env FROM_TF", Got: env["FROM_TF"], Want: "tf"},
		{Name: "custom_env FROM_UI", Got: env["FROM_UI"], Want: "ui"},
	}
}

func TestAgent_CustomEnvWORemoved_KeepsServerEnv(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var id string
	unmanaged := testlib.NewSnapshot[map[string]string]("unmanaged")
	steps := []resource.TestStep{
		{
			Config:            agentWriteOnlyEnvConfig(`{ FROM_TF = "tf" }`),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_agent.test", &id)},
		},
		{
			// Removing both attributes stops managing the env; it must not
			// write an empty one.
			PreConfig:         addVariableInMultica(t, cli, &id),
			Config:            agentWriteOnlyEnvConfig(""),
			ConfigStateChecks: []statecheck.StateCheck{unmanaged.RecordFunc(readAgentEnv(cli))},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: Multica archives an agent rather than deleting it.
	unmanaged.Check(t, expectEnvKept)
}
