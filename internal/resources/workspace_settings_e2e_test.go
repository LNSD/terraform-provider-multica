package resources_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// seededSettings holds keys the resource does not manage: one it does not
// know and one another endpoint writes.
var seededSettings = client.WorkspaceSettings{
	"tf_acc_unknown":           json.RawMessage(`{"kept":[1,2]}`),
	"system_wakeup_child_done": json.RawMessage(`true`),
}

func workspaceSettingsFullConfig(issuePrefix, agentContext, gitIdentityMode string) string {
	return fmt.Sprintf(`
resource "multica_workspace_settings" "test" {
  name                         = %q
  description                  = ""
  context                      = %q
  issue_prefix                 = %q
  github_enabled               = false
  github_pr_sidebar_enabled    = true
  github_auto_link_prs_enabled = false
  co_authored_by_enabled       = false
  pr_merge_status              = "none"
  agent_git_identity_mode      = %q
}
`, multicatest.Name("workspace"), agentContext, issuePrefix, gitIdentityMode)
}

// setWorkspaceSettingsDocument replaces the workspace's settings document.
func setWorkspaceSettingsDocument(t *testing.T, settings client.WorkspaceSettings) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	if _, err := multicaClient.Workspaces.Update(t.Context(), client.UpdateWorkspaceRequest{Settings: settings}); err != nil {
		t.Fatal(err)
	}
}

// workspaceStored fails unless workspace holds issuePrefix and its
// settings document holds every key in want, byte for byte as JSON values.
func workspaceStored(workspace *client.Workspace, issuePrefix string, want client.WorkspaceSettings) error {
	if workspace.IssuePrefix != issuePrefix {
		return fmt.Errorf("issue prefix is %q, want %q", workspace.IssuePrefix, issuePrefix)
	}
	for key, value := range want {
		if !jsonEqual(workspace.Settings[key], value) {
			return fmt.Errorf("settings key %q is %s, want %s", key, workspace.Settings[key], value)
		}
	}
	return nil
}

// getWorkspace reads the acceptance workspace from Multica.
func getWorkspace(ctx context.Context) (*client.Workspace, error) {
	multicaClient, err := acceptanceClient()
	if err != nil {
		return nil, err
	}
	return multicaClient.Workspaces.Get(ctx, multicaClient.WorkspaceID())
}

// readWorkspace is getWorkspace as a multicatest.Snapshot read.
func readWorkspace(ctx context.Context, _ *tfjson.State) (*client.Workspace, error) {
	return getWorkspace(ctx)
}

// assertWorkspaceStored fails t unless the recorded workspace passes
// workspaceStored.
func assertWorkspaceStored(t *testing.T, recorded *multicatest.Snapshot[*client.Workspace], issuePrefix string, want client.WorkspaceSettings) {
	t.Helper()
	workspace, ok := recorded.Object(t)
	if !ok {
		return
	}
	if err := workspaceStored(workspace, issuePrefix, want); err != nil {
		t.Errorf("%s: %v", recorded.Step(), err)
	}
}

func jsonEqual(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ja, _ := json.Marshal(x)
	jb, _ := json.Marshal(y)
	return string(ja) == string(jb)
}

// The test renames the workspace, changes its issue prefix and replaces its
// settings document, and restores them at the end, so run it only against a
// disposable workspace.
func TestAccWorkspaceSettings_SetChangeImport_KeepsUnmanagedSettings(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	// The original values are read before resource.Test, which would skip.
	if !multicatest.AcceptanceRun() {
		t.Skip("acceptance tests need TF_ACC")
	}
	multicaClient := requireAcceptanceClient(t)
	original, err := multicaClient.Workspaces.Get(t.Context(), multicaClient.WorkspaceID())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		description, agentContext := "", ""
		if original.Description != nil {
			description = *original.Description
		}
		if original.Context != nil {
			agentContext = *original.Context
		}
		restore := client.UpdateWorkspaceRequest{
			Name: &original.Name, Description: &description, Context: &agentContext,
			IssuePrefix: &original.IssuePrefix, Settings: original.Settings,
		}
		if _, err := multicaClient.Workspaces.Update(context.WithoutCancel(t.Context()), restore); err != nil {
			t.Errorf("restore workspace: %s", err)
		}
	})
	// A heredoc or file() ends in a newline, and CRLF must survive too.
	agentContext := "Answer in English.\r\nKeep PRs small.\n"
	resourceName := "multica_workspace_settings.test"
	emptied := multicatest.NewState("settings emptied")
	oneSet := multicatest.NewState("one setting set")
	oneSetStored := multicatest.NewSnapshot[*client.Workspace]("one setting set")
	oneSetAgain := multicatest.NewPlan("one setting set again")
	settingAll := multicatest.NewPlan("setting every setting")
	allSet := multicatest.NewState("every setting set")
	allSetStored := multicatest.NewSnapshot[*client.Workspace]("every setting set")
	allSetAgain := multicatest.NewPlan("every setting set again")
	restoredStored := multicatest.NewSnapshot[*client.Workspace]("prefix restored")
	steps := []resource.TestStep{
		{
			// A name that differs from the workspace's: create refuses to replace it.
			Config:      `resource "multica_workspace_settings" "test" { name = "tf-acc-differs" }`,
			ExpectError: regexp.MustCompile(`Workspace settings differ from the configuration`),
		},
		// An empty settings document: both imports plan no change.
		{
			PreConfig:         func() { setWorkspaceSettingsDocument(t, client.WorkspaceSettings{}) },
			Config:            `resource "multica_workspace_settings" "test" {}`,
			ConfigStateChecks: []statecheck.StateCheck{emptied.Record()},
		},
		{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
		{ResourceName: resourceName, ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// One settings attribute: every other key is carried through.
			PreConfig: func() { setWorkspaceSettingsDocument(t, seededSettings) },
			Config: `resource "multica_workspace_settings" "test" {
  github_pr_sidebar_enabled = false
}`,
			ConfigStateChecks: []statecheck.StateCheck{oneSet.Record(), oneSetStored.Record(readWorkspace)},
		},
		{
			// A second apply plans nothing, so it sends no request.
			Config: `resource "multica_workspace_settings" "test" {
  github_pr_sidebar_enabled = false
}`,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{oneSetAgain.Record()}},
		},
		{
			Config:            workspaceSettingsFullConfig("TFACC", agentContext, "bot"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{settingAll.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{allSet.Record(), allSetStored.Record(readWorkspace)},
		},
		{
			Config:           workspaceSettingsFullConfig("TFACC", agentContext, "bot"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{allSetAgain.Record()}},
		},
		// Every managed key is set: both imports plan no change.
		{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
		{ResourceName: resourceName, ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// The prefix set back restores the original keys; the Git
			// identity mode changes from bot to host.
			Config:            workspaceSettingsFullConfig(original.IssuePrefix, agentContext, "host"),
			ConfigStateChecks: []statecheck.StateCheck{restoredStored.Record(readWorkspace)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	emptied.Check(t,
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("co_authored_by_enabled"), knownvalue.Bool(true)),
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("pr_merge_status"), knownvalue.StringExact("done")),
		// An absent key reads as host.
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("agent_git_identity_mode"), knownvalue.StringExact("host")),
	)
	assertWorkspaceStored(t, oneSetStored, original.IssuePrefix, client.WorkspaceSettings{
		"tf_acc_unknown":            seededSettings["tf_acc_unknown"],
		"system_wakeup_child_done":  seededSettings["system_wakeup_child_done"],
		"github_pr_sidebar_enabled": json.RawMessage(`false`),
	})
	oneSet.Check(t,
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("id"), knownvalue.StringExact(os.Getenv(multicatest.EnvWorkspace))),
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("name"), knownvalue.StringExact(original.Name)),
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("github_enabled"), knownvalue.Bool(true)),
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("pr_merge_status"), knownvalue.StringExact("done")),
	)
	oneSetAgain.Check(t, plancheck.ExpectEmptyPlan())
	assertWorkspaceStored(t, allSetStored, "TFACC", client.WorkspaceSettings{
		"tf_acc_unknown":          seededSettings["tf_acc_unknown"],
		"github_enabled":          json.RawMessage(`false`),
		"pr_merge_status":         json.RawMessage(`"none"`),
		"agent_git_identity_mode": json.RawMessage(`"bot"`),
	})
	settingAll.Check(t, plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate))
	allSet.Check(t,
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("description"), knownvalue.StringExact("")),
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("context"), knownvalue.StringExact(agentContext)),
		// The master switch off does not hide the stored sidebar value.
		statecheck.ExpectKnownValue(resourceName, tfjsonpath.New("github_pr_sidebar_enabled"), knownvalue.Bool(true)),
	)
	allSetAgain.Check(t, plancheck.ExpectEmptyPlan())
	assertWorkspaceStored(t, restoredStored, original.IssuePrefix, client.WorkspaceSettings{
		"tf_acc_unknown":          seededSettings["tf_acc_unknown"],
		"agent_git_identity_mode": json.RawMessage(`"host"`),
	})
	// Destroy changes nothing, so the workspace keeps the last prefix.
	if workspace, err := getWorkspace(t.Context()); err != nil {
		t.Errorf("destroyed: reading the workspace: %v", err)
	} else if err := workspaceStored(workspace, original.IssuePrefix, nil); err != nil {
		t.Errorf("destroyed: %v", err)
	}
}
