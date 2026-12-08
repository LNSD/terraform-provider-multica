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
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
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

// checkWorkspaceAvatarCleared fails unless the workspace has no picture,
// which is what destroying the resource leaves.
func checkWorkspaceAvatarCleared(_ *terraform.State) error {
	multicaClient, err := acceptanceClient()
	if err != nil {
		return err
	}
	workspace, err := multicaClient.Workspaces.Get(context.Background(), multicaClient.WorkspaceID())
	if err != nil {
		return err
	}
	if workspace.AvatarURL != nil && *workspace.AvatarURL != "" {
		// The URL may carry a download signature, so it is not quoted.
		return fmt.Errorf("workspace avatar is still set after destroy, want it cleared")
	}
	return nil
}

// The test changes the workspace's picture, so run it only against a
// disposable workspace.
func TestAccWorkspaceAvatar_SetChangeImportClear_ConvergesWithConfig(t *testing.T) {
	//* Given
	requireServerEnv(t)
	steps := []resource.TestStep{
		{
			Config: workspaceAvatarConfig("https://example.com/tf-acc/one.png"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_workspace_avatar.test", tfjsonpath.New("id"), knownvalue.StringExact(os.Getenv("MULTICA_WORKSPACE"))),
				statecheck.ExpectKnownValue("multica_workspace_avatar.test", tfjsonpath.New("avatar_url"), knownvalue.StringExact("https://example.com/tf-acc/one.png")),
			},
		},
		{
			Config:            workspaceAvatarConfig("https://example.com/tf-acc/two.png"),
			ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue("multica_workspace_avatar.test", tfjsonpath.New("avatar_url"), knownvalue.StringExact("https://example.com/tf-acc/two.png"))},
		},
		{
			ResourceName:      "multica_workspace_avatar.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_workspace_avatar.test",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
		{
			// An upload in private storage is served under a signed URL,
			// which must not show as a change.
			Config: workspaceUploadedAvatarConfig(blackPixelPNG),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs("multica_workspace_avatar.test", tfjsonpath.New("avatar_url"), "multica_file.logo", tfjsonpath.New("url"), compare.ValuesSame()),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkWorkspaceAvatarCleared,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and CheckDestroy, and failed t
	// on a mismatch.
}

// setWorkspaceAvatar sets the workspace's picture outside Terraform.
func setWorkspaceAvatar(t *testing.T, avatarURL string) {
	t.Helper()
	multicaClient, err := acceptanceClient()
	if err != nil {
		t.Fatal(err)
	}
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
	existingURL := "https://example.com/tf-acc/existing.png"
	steps := []resource.TestStep{
		{
			PreConfig:   func() { setWorkspaceAvatar(t, existingURL) },
			Config:      workspaceAvatarConfig("https://example.com/tf-acc/configured.png"),
			ExpectError: regexp.MustCompile(`terraform import multica_workspace_avatar\.<name>`),
		},
		// An import block, not an ImportState step: after an ExpectError step
		// the ImportState step fails in the harness with an inconsistent
		// dependency lock file.
		{
			Config: workspaceAvatarImportExistingConfig(os.Getenv("MULTICA_WORKSPACE"), existingURL),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_workspace_avatar.test", tfjsonpath.New("avatar_url"), knownvalue.StringExact(existingURL)),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkWorkspaceAvatarCleared,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}
