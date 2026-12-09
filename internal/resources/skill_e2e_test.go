package resources_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func skillConfig(runtimeID, name, files, skillIDs string) string {
	return fmt.Sprintf(`
resource "multica_skill" "test" {
  name        = %[2]q
  description = "terraform acceptance test"
  content     = "# Test skill"
  %[3]s
}

resource "multica_agent" "test" {
  name       = "%[2]s-agent"
  runtime_id = %[1]q
  skill_ids  = %[4]s
}
`, runtimeID, name, files, skillIDs)
}

func TestAccSkill_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := testName("skill")
	// SKILL.md is the skill's content, so source_dir leaves it out.
	sourceDir := t.TempDir()
	for filePath, content := range map[string]string{"SKILL.md": "# Test skill", "a.md": "a3", "scripts/c.sh": "c"} {
		full := filepath.Join(sourceDir, filePath)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	steps := []resource.TestStep{
		{
			Config: skillConfig(runtimeID, name, `files = { "a.md" = "a", "b.md" = "b" }`, `[multica_skill.test.id]`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files"), knownvalue.MapSizeExact(2)),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("skill_ids"), knownvalue.ListSizeExact(1)),
			},
		},
		{
			Config: skillConfig(runtimeID, name, `files = { "a.md" = "a2" }`, `[]`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files"), knownvalue.MapSizeExact(1)),
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files").AtMapKey("a.md"), knownvalue.StringExact("a2")),
				statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("skill_ids"), knownvalue.ListSizeExact(0)),
			},
		},
		{ResourceName: "multica_skill.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_skill.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			Config: skillConfig(runtimeID, name, fmt.Sprintf("source_dir = %q", sourceDir), `[]`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files"), knownvalue.MapSizeExact(0)),
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files_sha256"), knownvalue.MapExact(map[string]knownvalue.Check{
					// sha256("a3") and sha256("c")
					"a.md":         knownvalue.StringExact("f46dd28a5499d8efef0b8fb8ee1ec1c5a5e407c9381741d576ba8deb4f59ec3f"),
					"scripts/c.sh": knownvalue.StringExact("2e7d2c03a9507ae265ecf5b5356885a53393a2029d241394997265a1a25aefc6"),
				})),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkSkillDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

// getSkill is the lookup checkDestroyed runs for multica_skill.
func getSkill(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Skills.Get(ctx, client.SkillID(id))
	return err
}

// checkSkillDestroyed is the CheckDestroy of every multica_skill test.
func checkSkillDestroyed(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return checkDestroyed(t, "multica_skill", getSkill)
}

func TestAccSkill_Query_FindsSkill(t *testing.T) {
	//* Given
	name := testName("skill-query")
	var id string
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_skill" "test" {
  name    = %q
  content = "# Test skill"
}
`, name),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryFinds("multica_skill", idOf(&id)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkSkillDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
