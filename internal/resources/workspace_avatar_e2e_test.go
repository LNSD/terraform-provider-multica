package resources_test

import (
	"context"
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
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func workspaceAvatarConfig(avatarURL string) string {
	return fmt.Sprintf(`
resource "multica_workspace_avatar" "test" {
  avatar_url = %q
}
`, avatarURL)
}

func workspaceUploadedAvatarConfig(contentBase64 string) string {
	return fmt.Sprintf(`
resource "multica_file" "logo" {
  filename       = "logo.png"
  content_base64 = %q
}

resource "multica_workspace_avatar" "test" {
  avatar_url = multica_file.logo.url
}
`, contentBase64)
}

// assertWorkspaceAvatarCleared fails t unless the workspace has no
// picture, which is what destroying the resource leaves.
func assertWorkspaceAvatarCleared(t *testing.T) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	workspace, err := multicaClient.Workspaces.Get(t.Context(), multicaClient.WorkspaceID())
	if err != nil {
		t.Errorf("reading the workspace after destroy: %v", err)
		return
	}
	if workspace.AvatarURL != nil && *workspace.AvatarURL != "" {
		// The URL may carry a download signature, so it is not quoted.
		t.Errorf("workspace avatar is still set after destroy, want it cleared")
	}
}

// The test changes the workspace's picture, so run it only against a
// disposable workspace.
func TestAccWorkspaceAvatar_SetChangeImportClear_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	set := multicatest.NewState("set")
	changing := multicatest.NewPlan("changing")
	changed := multicatest.NewState("changed")
	uploaded := multicatest.NewState("uploaded")
	steps := []resource.TestStep{
		{Config: workspaceAvatarConfig("https://example.com/tf-acc/one.png"), ConfigStateChecks: []statecheck.StateCheck{set.Record()}},
		{
			Config:            workspaceAvatarConfig("https://example.com/tf-acc/two.png"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{changing.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{changed.Record()},
		},
		{ResourceName: "multica_workspace_avatar.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_workspace_avatar.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// An upload in private storage is served under a signed URL,
			// which must not show as a change.
			Config:            workspaceUploadedAvatarConfig(blackPixelPNG),
			ConfigStateChecks: []statecheck.StateCheck{uploaded.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	set.Check(t,
		statecheck.ExpectKnownValue("multica_workspace_avatar.test", tfjsonpath.New("id"), knownvalue.StringExact(os.Getenv(multicatest.EnvWorkspace))),
		statecheck.ExpectKnownValue("multica_workspace_avatar.test", tfjsonpath.New("avatar_url"), knownvalue.StringExact("https://example.com/tf-acc/one.png")),
	)
	changing.Check(t, plancheck.ExpectResourceAction("multica_workspace_avatar.test", plancheck.ResourceActionUpdate))
	changed.Check(t, statecheck.ExpectKnownValue("multica_workspace_avatar.test", tfjsonpath.New("avatar_url"), knownvalue.StringExact("https://example.com/tf-acc/two.png")))
	uploaded.Check(t, statecheck.CompareValuePairs("multica_workspace_avatar.test", tfjsonpath.New("avatar_url"), "multica_file.logo", tfjsonpath.New("url"), compare.ValuesSame()))
	assertWorkspaceAvatarCleared(t)
}

// The test changes the workspace's picture, so run it only against a
// disposable workspace.
func TestAccWorkspaceAvatar_ClearedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	vanished := newRecreation("multica_workspace_avatar.test")
	steps := vanished.steps(t, workspaceAvatarConfig("https://example.com/tf-acc/cleared.png"),
		func(ctx context.Context, c *client.Client, _ func(string) string) error {
			return c.Workspaces.SetAvatarURL(ctx, "")
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertWorkspaceAvatarCleared(t)
}

// setWorkspaceAvatar sets the workspace's picture outside Terraform.
func setWorkspaceAvatar(t *testing.T, avatarURL string) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	if err := multicaClient.Workspaces.SetAvatarURL(t.Context(), avatarURL); err != nil {
		t.Fatalf("SetAvatarURL() error = %v", err)
	}
}

func workspaceAvatarImportExistingConfig(workspaceID, avatarURL string) string {
	return fmt.Sprintf(`
import {
  to = multica_workspace_avatar.test
  id = %q
}
`, workspaceID) + workspaceAvatarConfig(avatarURL)
}

// The test changes the workspace's picture, so run it only against a
// disposable workspace.
func TestAccWorkspaceAvatar_CreateOverExistingAvatar_RefusesThenImportKeepsIt(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	existingURL := "https://example.com/tf-acc/existing.png"
	var failed multicatest.Errors
	imported := multicatest.NewState("imported")
	steps := []resource.TestStep{
		{
			PreConfig: func() { setWorkspaceAvatar(t, existingURL) },
			Config:    workspaceAvatarConfig("https://example.com/tf-acc/configured.png"),
		},
		// An import block, not an ImportState step: after a failed step the
		// ImportState step fails in the harness with an inconsistent
		// dependency lock file.
		{
			Config:            workspaceAvatarImportExistingConfig(os.Getenv(multicatest.EnvWorkspace), existingURL),
			ConfigStateChecks: []statecheck.StateCheck{imported.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`terraform import multica_workspace_avatar\.<name>`))
	imported.Check(t, statecheck.ExpectKnownValue("multica_workspace_avatar.test", tfjsonpath.New("avatar_url"), knownvalue.StringExact(existingURL)))
	assertWorkspaceAvatarCleared(t)
}
