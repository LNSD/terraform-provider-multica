package datasources_test

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// envWorkspace names the workspace the provider is configured for.
const envWorkspace = "MULTICA_WORKSPACE"

// requireWorkspaceID returns the test workspace, failing an acceptance run
// that lacks it. Without TF_ACC, resource.Test skips the test.
func requireWorkspaceID(t *testing.T) string {
	t.Helper()
	workspaceID := os.Getenv(envWorkspace)
	if workspaceID == "" && os.Getenv("TF_ACC") != "" {
		t.Fatalf("%s must be set for acceptance tests", envWorkspace)
	}
	return workspaceID
}

func TestAccWorkspace_OfTheProvider_ReadsTheWorkspace(t *testing.T) {
	//* Given
	workspaceID := requireWorkspaceID(t)
	// The workspace `just test-acceptance-workspace` creates, with the slug
	// "acceptance".
	config := `data "multica_workspace" "test" {}`

	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories(),
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: a data source creates nothing.
	// The multica_workspace_settings tests may change the name, issue prefix
	// and settings meanwhile, so only their presence is checked.
	applied.Check(t,
		statecheck.ExpectKnownValue("data.multica_workspace.test", tfjsonpath.New("id"), knownvalue.StringExact(workspaceID)),
		statecheck.ExpectKnownValue("data.multica_workspace.test", tfjsonpath.New("slug"), knownvalue.StringExact("acceptance")),
		statecheck.ExpectKnownValue("data.multica_workspace.test", tfjsonpath.New("name"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("data.multica_workspace.test", tfjsonpath.New("issue_prefix"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("data.multica_workspace.test", tfjsonpath.New("agent_git_identity_mode"), knownvalue.NotNull()),
	)
}
