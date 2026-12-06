package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func issueStatusConfig(name, color, icon string) string {
	return fmt.Sprintf(`
resource "multica_issue_status" "test" {
  name        = %q
  category    = "started"
  description = "terraform acceptance test"
  color       = %q
  icon        = %q
}
`, name, color, icon)
}

func TestAccIssueStatus_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := fmt.Sprintf("tf-acc-status-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: issueStatusConfig(name, "#3b82f6", "half"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_issue_status.test", "id"),
				resource.TestCheckResourceAttrSet("multica_issue_status.test", "key"),
				resource.TestCheckResourceAttr("multica_issue_status.test", "category", "started"),
				resource.TestCheckResourceAttr("multica_issue_status.test", "icon", "half"),
			),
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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_issue_status.test", "name", name+"-renamed"),
				resource.TestCheckResourceAttr("multica_issue_status.test", "description", ""),
				resource.TestCheckResourceAttr("multica_issue_status.test", "color", "#ef4444"),
				resource.TestCheckResourceAttr("multica_issue_status.test", "icon", ""),
			),
		},
		{
			ResourceName:      "multica_issue_status.test",
			ImportState:       true,
			ImportStateVerify: true,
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

func TestAccIssueStatus_DestroyThenCreateSameName_Succeeds(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := fmt.Sprintf("tf-acc-status-again-%d", os.Getpid())
	var firstKey string
	steps := []resource.TestStep{
		{
			Config: issueStatusConfig(name, "#3b82f6", ""),
			Check: func(s *terraform.State) error {
				firstKey = s.RootModule().Resources["multica_issue_status.test"].Primary.Attributes["key"]
				return nil
			},
		},
		// An empty configuration destroys (archives) the status.
		{Config: ` `},
		{
			Config: issueStatusConfig(name, "#3b82f6", ""),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_issue_status.test", "name", name),
				func(s *terraform.State) error {
					// The archived status keeps its key, so the new one gets another.
					key := s.RootModule().Resources["multica_issue_status.test"].Primary.Attributes["key"]
					if key == firstKey {
						return fmt.Errorf("key = %q, want a key other than the archived status's %q", key, firstKey)
					}
					return nil
				},
			),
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

func TestAccIssueStatus_ArchivedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	requireServerEnv(t)
	name := fmt.Sprintf("tf-acc-status-archived-%d", os.Getpid())
	var firstID string
	steps := []resource.TestStep{
		{
			Config: issueStatusConfig(name, "#3b82f6", ""),
			Check: func(s *terraform.State) error {
				firstID = s.RootModule().Resources["multica_issue_status.test"].Primary.ID
				return nil
			},
		},
		{
			PreConfig: func() { archiveIssueStatus(t, firstID) },
			Config:    issueStatusConfig(name, "#3b82f6", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_issue_status.test", plancheck.ResourceActionCreate),
				},
			},
			Check: func(s *terraform.State) error {
				if id := s.RootModule().Resources["multica_issue_status.test"].Primary.ID; id == firstID {
					return fmt.Errorf("id = %q, want a new status", id)
				}
				return nil
			},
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
	if err := issueStatusesClient(t).Archive(context.Background(), client.IssueStatusID(id)); err != nil {
		t.Fatalf("IssueStatuses.Archive() error = %v", err)
	}
}

// builtInIssueStatusID returns the ID of the built-in status with the given key.
func builtInIssueStatusID(t *testing.T, key string) string {
	t.Helper()
	if os.Getenv("TF_ACC") == "" {
		return ""
	}
	statuses, err := issueStatusesClient(t).List(context.Background())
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
