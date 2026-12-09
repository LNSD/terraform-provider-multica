package resources_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func issueStatusConfig(name, icon string) string {
	return fmt.Sprintf(`
resource "multica_issue_status" "test" {
  name        = %q
  category    = "started"
  description = "terraform acceptance test"
  color       = "#3b82f6"
  icon        = %q
}
`, name, icon)
}

func TestAccIssueStatus_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("status")
	created := multicatest.NewState("created")
	updating := multicatest.NewPlan("updating")
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: issueStatusConfig(name, "half"), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{
			Config: fmt.Sprintf(`
resource "multica_issue_status" "test" {
  name     = %q
  category = "started"
  color    = "#ef4444"
}
`, name+"-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{updating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
		{ResourceName: "multica_issue_status.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_issue_status.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an issue status and never deletes it.
	created.Check(t,
		statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("key"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("category"), knownvalue.StringExact("started")),
		statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("icon"), knownvalue.StringExact("half")),
	)
	updating.Check(t, plancheck.ExpectResourceAction("multica_issue_status.test", plancheck.ResourceActionUpdate))
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-renamed")),
		// Left unset, description and icon keep what the server holds.
		statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("description"), knownvalue.StringExact("terraform acceptance test")),
		statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("color"), knownvalue.StringExact("#ef4444")),
		statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("icon"), knownvalue.StringExact("half")),
	)
}

func TestAccIssueStatus_DestroyThenCreateSameName_Succeeds(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("status-again")
	created := multicatest.NewState("created")
	recreated := multicatest.NewState("recreated")
	steps := []resource.TestStep{
		{Config: issueStatusConfig(name, ""), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		// An empty configuration destroys (archives) the status.
		{Config: ` `},
		{Config: issueStatusConfig(name, ""), ConfigStateChecks: []statecheck.StateCheck{recreated.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an issue status and never deletes it.
	// The archived status keeps its key, so the new one gets another.
	keyDiffers := statecheck.CompareValue(compare.ValuesDiffer())
	created.Check(t, keyDiffers.AddStateValue("multica_issue_status.test", tfjsonpath.New("key")))
	recreated.Check(t,
		statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("name"), knownvalue.StringExact(name)),
		keyDiffers.AddStateValue("multica_issue_status.test", tfjsonpath.New("key")),
	)
}

func TestAccIssueStatus_ArchivedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := testName("status-archived")
	var firstID string
	created := multicatest.NewState("created")
	recreating := multicatest.NewPlan("recreating")
	recreated := multicatest.NewState("recreated")
	steps := []resource.TestStep{
		{
			Config: issueStatusConfig(name, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("id"), captureString{&firstID}),
			},
		},
		{
			PreConfig:         func() { archiveIssueStatus(t, firstID) },
			Config:            issueStatusConfig(name, ""),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{recreating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{recreated.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an issue status and never deletes it.
	idDiffers := statecheck.CompareValue(compare.ValuesDiffer())
	created.Check(t, idDiffers.AddStateValue("multica_issue_status.test", tfjsonpath.New("id")))
	recreating.Check(t, plancheck.ExpectResourceAction("multica_issue_status.test", plancheck.ResourceActionCreate))
	recreated.Check(t, idDiffers.AddStateValue("multica_issue_status.test", tfjsonpath.New("id")))
}

func TestAccIssueStatus_ImportBuiltIn_Refuses(t *testing.T) {
	//* Given
	requireServerEnv(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{
		{
			// An import block, so the import needs no earlier step.
			Config: fmt.Sprintf(`
import {
  to = multica_issue_status.test
  id = %q
}

resource "multica_issue_status" "test" {
  name     = "Todo"
  category = "unstarted"
}
`, builtInIssueStatusID(t, "todo")),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the import is refused, so the test creates nothing.
	failed.Match(t, regexp.MustCompile(`Built-in issue status cannot be managed`))
}

// issueStatusesClient returns a client for changes made outside Terraform.
func issueStatusesClient(t *testing.T) *client.IssueStatusesService {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	return multicaClient.IssueStatuses
}

// archiveIssueStatus archives a status as a user would in the UI.
func archiveIssueStatus(t *testing.T, id string) {
	t.Helper()
	if err := issueStatusesClient(t).Archive(t.Context(), client.IssueStatusID(id)); err != nil {
		t.Fatalf("IssueStatuses.Archive() error = %v", err)
	}
}

// builtInIssueStatusID returns the ID of the built-in status with the given key.
func builtInIssueStatusID(t *testing.T, key string) string {
	t.Helper()
	if !acceptanceRun() {
		return ""
	}
	statuses, err := issueStatusesClient(t).List(t.Context())
	if err != nil {
		t.Fatalf("IssueStatuses.List() error = %v", err)
	}
	for _, status := range statuses {
		if status.Key == key && status.IsSystem {
			return string(status.ID)
		}
	}
	t.Fatalf("no built-in issue status with key %q", key)
	return ""
}

func TestAccIssueStatus_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	name := testName("status-query")
	kept := fmt.Sprintf(`
resource "multica_issue_status" "kept" {
  name     = "%[1]s-kept"
  category = "started"
}
`, name)
	archived := fmt.Sprintf(`
resource "multica_issue_status" "archived" {
  name     = "%[1]s-archived"
  category = "started"
}
`, name)
	var keptID, archivedID string
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: kept + archived,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_issue_status.kept", tfjsonpath.New("id"), captureString{into: &keptID}),
				statecheck.ExpectKnownValue("multica_issue_status.archived", tfjsonpath.New("id"), captureString{into: &archivedID}),
			},
		},
		{
			// Destroying archived archives it on the server.
			Config: kept,
		},
		queryStep("multica_issue_status", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an issue status and never deletes it.
	listed.Check(t, expectFinds("multica_issue_status", idOf(&keptID), idOf(&archivedID))...)
}

func TestAccIssueStatus_Query_OmitsBuiltInStatuses(t *testing.T) {
	//* Given
	requireServerEnv(t)
	builtIn := builtInIssueStatuses(t)
	name := testName("status-builtin-query")
	var id string
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_issue_status" "test" {
  name     = %q
  category = "started"
}
`, name),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_issue_status", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives an issue status and never deletes it.
	listed.Check(t, expectFinds("multica_issue_status", idOf(&id), builtIn...)...)
}

// builtInIssueStatuses returns the identities of the workspace's built-in
// issue statuses, failing t when there are none to check.
func builtInIssueStatuses(t *testing.T) []map[string]knownvalue.Check {
	t.Helper()
	// This runs before resource.Test can skip, so skip the server call here.
	if !acceptanceRun() {
		return nil
	}
	multicaClient := requireAcceptanceClient(t)
	statuses, err := multicaClient.IssueStatuses.List(t.Context())
	if err != nil {
		t.Fatalf("IssueStatuses.List() error = %v", err)
	}
	var identities []map[string]knownvalue.Check
	for _, status := range statuses {
		if status.IsSystem {
			identities = append(identities, map[string]knownvalue.Check{"id": knownvalue.StringExact(string(status.ID))})
		}
	}
	if len(identities) == 0 {
		t.Fatalf("IssueStatuses.List() has no built-in status, want at least one")
	}
	return identities
}
