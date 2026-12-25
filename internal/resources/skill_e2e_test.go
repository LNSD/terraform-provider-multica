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
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("skill")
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
	created := multicatest.NewState("created")
	updated := multicatest.NewState("updated")
	fromDir := multicatest.NewState("from source_dir")
	steps := []resource.TestStep{
		{
			Config:            skillConfig(runtimeID, name, `files = { "a.md" = "a", "b.md" = "b" }`, `[multica_skill.test.id]`),
			ConfigStateChecks: []statecheck.StateCheck{created.Record()},
		},
		{
			Config:            skillConfig(runtimeID, name, `files = { "a.md" = "a2" }`, `[]`),
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{ResourceName: "multica_skill.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_skill.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			Config:            skillConfig(runtimeID, name, fmt.Sprintf("source_dir = %q", sourceDir), `[]`),
			ConfigStateChecks: []statecheck.StateCheck{fromDir.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files"), knownvalue.MapSizeExact(2)),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("skill_ids"), knownvalue.ListSizeExact(1)),
	)
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files"), knownvalue.MapSizeExact(1)),
		statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files").AtMapKey("a.md"), knownvalue.StringExact("a2")),
		statecheck.ExpectKnownValue("multica_agent.test", tfjsonpath.New("skill_ids"), knownvalue.ListSizeExact(0)),
	)
	fromDir.Check(t,
		statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files"), knownvalue.MapSizeExact(0)),
		statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files_sha256"), knownvalue.MapExact(map[string]knownvalue.Check{
			// sha256("a3") and sha256("c")
			"a.md":         knownvalue.StringExact("f46dd28a5499d8efef0b8fb8ee1ec1c5a5e407c9381741d576ba8deb4f59ec3f"),
			"scripts/c.sh": knownvalue.StringExact("2e7d2c03a9507ae265ecf5b5356885a53393a2029d241394997265a1a25aefc6"),
		})),
	)
	assertSameID(t, "multica_skill.test", created, updated, fromDir)
	assertDestroyed(t, fromDir, "multica_skill", getSkill)
}

func TestAccSkill_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	name := multicatest.Name("skill-deleted")
	vanished := newRecreation("multica_skill.test")
	steps := vanished.steps(t, skillConfig(runtimeID, name, "", "[]"),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Skills.Delete(ctx, client.SkillID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_skill", getSkill)
}

// getSkill is the lookup assertDestroyed runs for multica_skill.
func getSkill(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Skills.Get(ctx, client.SkillID(id))
	return err
}

func TestAccSkill_Query_FindsSkill(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("skill-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_skill" "test" {
  name    = %q
  content = "# Test skill"
}
`, name),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_skill", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_skill", idOf(&id))...)
	assertDestroyed(t, created, "multica_skill", getSkill)
}
