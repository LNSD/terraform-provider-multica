package resources_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// roundTripConfig declares every resource with a free-text or JSON attribute.
// Text attributes take text, or a heredoc ending in a newline; JSON
// attributes take documents with unsorted keys and extra whitespace. file is
// the path of a file holding text, read with file().
func roundTripConfig(runtimeID, name, text, file string) string {
	return fmt.Sprintf(`
locals {
  text    = %[3]q
  file    = file(%[4]q)
  heredoc = <<-EOT
    # Heading

    Body line.
  EOT
}

resource "multica_mcp_server" "test" {
  name   = "%[2]s-mcp"
  config = "{ \"url\" : \"https://example.com/mcp\",  \"headers\": {\"b\": \"2\", \"a\": \"1\"} }"
}

resource "multica_skill" "test" {
  name        = "%[2]s-skill"
  description = local.text
  content     = local.file
  files       = { "text.md" = local.text, "heredoc.md" = local.heredoc, "file.md" = local.file }
}

resource "multica_agent" "test" {
  name         = "%[2]s-agent"
  runtime_id   = %[1]q
  description  = local.text
  instructions = local.file
  mcp_config   = "{ \"z\": {\"command\" : \"npx\"},  \"a\": {\"url\": \"https://example.com\"} }"
}

resource "multica_doc" "test" {
  title   = "%[2]s-doc"
  content = local.file
}

resource "multica_project" "test" {
  title       = "%[2]s-project"
  description = local.text
}
`, runtimeID, name, text, file)
}

// testRoundTrip applies roundTripConfig with text, also written to a file,
// then plans it again, and returns the recorded state of the apply and the
// recorded second plan. resource.Test has destroyed everything when it
// returns.
func testRoundTrip(t *testing.T, label, text string) (*multicatest.State, *multicatest.Plan) {
	t.Helper()
	runtimeID := requireAcceptanceEnv(t)
	file := filepath.Join(t.TempDir(), "text.md")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	config := roundTripConfig(runtimeID, testName("roundtrip-"+label), text, file)
	applied := multicatest.NewState("applied")
	replanned := multicatest.NewPlan("replanned")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}},
			{Config: config, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{replanned.Record()}}},
		},
	})
	return applied, replanned
}

// assertRoundTrip fails t unless the second plan was empty and destroy
// removed what it deletes.
func assertRoundTrip(t *testing.T, applied *multicatest.State, replanned *multicatest.Plan) {
	t.Helper()
	replanned.Check(t, plancheck.ExpectEmptyPlan())
	assertDestroyed(t, applied, "multica_mcp_server", getMCPServer)
	assertDestroyed(t, applied, "multica_skill", getSkill)
	assertLeftInPlace(t, applied, "multica_doc", getDoc)
	assertDestroyed(t, applied, "multica_project", getProject)
}

func TestAccRoundTrip_LFText_SecondPlanEmpty(t *testing.T) {
	//* Given
	text := "line one\nline two\n"

	//* When
	applied, replanned := testRoundTrip(t, "lf", text)

	//* Then
	assertRoundTrip(t, applied, replanned)
}

func TestAccRoundTrip_CRLFText_SecondPlanEmpty(t *testing.T) {
	//* Given
	text := "line one\r\nline two\r\n"

	//* When
	applied, replanned := testRoundTrip(t, "crlf", text)

	//* Then
	assertRoundTrip(t, applied, replanned)
}

func TestAccRoundTrip_PaddedText_SecondPlanEmpty(t *testing.T) {
	//* Given
	text := "  padded  \n\n"

	//* When
	applied, replanned := testRoundTrip(t, "padded", text)

	//* Then
	assertRoundTrip(t, applied, replanned)
}
