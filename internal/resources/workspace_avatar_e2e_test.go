package resources_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/internal/client"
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
	multicaClient, err := client.New(client.Config{
		ServerURL:   os.Getenv("MULTICA_SERVER_URL"),
		Token:       os.Getenv("MULTICA_TOKEN"),
		WorkspaceID: client.WorkspaceID(os.Getenv("MULTICA_WORKSPACE")),
	})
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

// checkAvatarIsFileURL fails unless the workspace avatar is the uploaded
// file's URL. Unlike TestCheckResourceAttrPair, it does not quote the URLs,
// which carry a download signature.
func checkAvatarIsFileURL(state *terraform.State) error {
	avatar := state.RootModule().Resources["multica_workspace_avatar.test"]
	file := state.RootModule().Resources["multica_file.logo"]
	if avatar == nil || file == nil {
		return fmt.Errorf("multica_workspace_avatar.test or multica_file.logo is missing from the state")
	}
	if avatar.Primary.Attributes["avatar_url"] != file.Primary.Attributes["url"] {
		return fmt.Errorf("multica_workspace_avatar.test avatar_url differs from multica_file.logo url")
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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_workspace_avatar.test", "id", os.Getenv("MULTICA_WORKSPACE")),
				resource.TestCheckResourceAttr("multica_workspace_avatar.test", "avatar_url", "https://example.com/tf-acc/one.png"),
			),
		},
		{
			Config: workspaceAvatarConfig("https://example.com/tf-acc/two.png"),
			Check:  resource.TestCheckResourceAttr("multica_workspace_avatar.test", "avatar_url", "https://example.com/tf-acc/two.png"),
		},
		{
			ResourceName:      "multica_workspace_avatar.test",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			// An upload in private storage is served under a signed URL,
			// which must not show as a change.
			Config: workspaceUploadedAvatarConfig(blackPixelPNG),
			Check:  checkAvatarIsFileURL,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkWorkspaceAvatarCleared,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
}
