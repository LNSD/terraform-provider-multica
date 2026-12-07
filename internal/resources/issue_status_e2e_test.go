package resources_test

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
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
	name := fmt.Sprintf("tf-acc-status-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: issueStatusConfig(name, "half"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("key"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("category"), knownvalue.StringExact("started")),
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("icon"), knownvalue.StringExact("half")),
			},
		},
		{
			Config: fmt.Sprintf(`
resource "multica_issue_status" "test" {
  name     = %q
  category = "started"
  color    = "#ef4444"
}
`, name+"-renamed"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_issue_status.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-renamed")),
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("color"), knownvalue.StringExact("#ef4444")),
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("icon"), knownvalue.StringExact("")),
			},
		},
		{
			ResourceName:      "multica_issue_status.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_issue_status.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives an issue status and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccIssueStatus_DestroyThenCreateSameName_Succeeds(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := fmt.Sprintf("tf-acc-status-again-%d", os.Getpid())
	// The archived status keeps its key, so the new one gets another.
	keyDiffers := statecheck.CompareValue(compare.ValuesDiffer())
	steps := []resource.TestStep{
		{
			Config: issueStatusConfig(name, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				keyDiffers.AddStateValue("multica_issue_status.test", tfjsonpath.New("key")),
			},
		},
		// An empty configuration destroys (archives) the status.
		{Config: ` `},
		{
			Config: issueStatusConfig(name, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("name"), knownvalue.StringExact(name)),
				keyDiffers.AddStateValue("multica_issue_status.test", tfjsonpath.New("key")),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives an issue status and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccIssueStatus_ArchivedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := fmt.Sprintf("tf-acc-status-archived-%d", os.Getpid())
	var firstID string
	idDiffers := statecheck.CompareValue(compare.ValuesDiffer())
	steps := []resource.TestStep{
		{
			Config: issueStatusConfig(name, ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_issue_status.test", tfjsonpath.New("id"), captureString{&firstID}),
				idDiffers.AddStateValue("multica_issue_status.test", tfjsonpath.New("id")),
			},
		},
		{
			PreConfig: func() { archiveIssueStatus(t, firstID) },
			Config:    issueStatusConfig(name, ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_issue_status.test", plancheck.ResourceActionCreate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				idDiffers.AddStateValue("multica_issue_status.test", tfjsonpath.New("id")),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives an issue status and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccIssueStatus_ImportBuiltIn_Refuses(t *testing.T) {
	//* Given
	requireServerEnv(t)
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
			ExpectError: regexp.MustCompile(`Built-in issue status cannot be managed`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives an issue status and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the import was refused.
}

// issueStatusesClient returns a client for changes made outside Terraform.
func issueStatusesClient(t *testing.T) *client.IssueStatusesService {
	t.Helper()
	multicaClient, err := client.New(client.Config{
		ServerURL:   os.Getenv("MULTICA_SERVER_URL"),
		Token:       os.Getenv("MULTICA_TOKEN"),
		WorkspaceID: client.WorkspaceID(os.Getenv("MULTICA_WORKSPACE")),
	})
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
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
	if os.Getenv("TF_ACC") == "" {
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
