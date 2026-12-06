package resources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// Two 1x1 PNG images, one black and one white.
const (
	blackPixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAAAAAA6fptVAAAACklEQVR4nGNgAAAAAgABSK+kcQAAAABJRU5ErkJggg=="
	whitePixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAAAAAA6fptVAAAACklEQVR4nGP4DwABAQEANl9ngAAAAABJRU5ErkJggg=="
)

// uploadedAvatarFixture is an uploaded image used as an agent's avatar.
type uploadedAvatarFixture struct {
	runtimeID     string
	agentName     string
	contentBase64 string
}

func agentWithUploadedAvatar(f uploadedAvatarFixture) string {
	return fmt.Sprintf(`
resource "multica_file" "avatar" {
  filename       = "avatar.png"
  content_base64 = %q
}

resource "multica_agent" "test" {
  name       = %q
  runtime_id = %q
  avatar_url = multica_file.avatar.url
}
`, f.contentBase64, f.agentName, f.runtimeID)
}

func TestAccFile_UploadAsAvatarThenReplace_ConvergesWithConfig(t *testing.T) {
	//* Given
	runtimeID := requireAcceptanceEnv(t)
	name := fmt.Sprintf("tf-acc-file-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: agentWithUploadedAvatar(uploadedAvatarFixture{
				runtimeID:     runtimeID,
				agentName:     name,
				contentBase64: blackPixelPNG,
			}),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_file.avatar", "id"),
				resource.TestCheckResourceAttr("multica_file.avatar", "content_type", "image/png"),
				resource.TestCheckResourceAttrPair("multica_agent.test", "avatar_url", "multica_file.avatar", "url"),
			),
		},
		{
			// New content uploads a new file and points the agent at it.
			Config: agentWithUploadedAvatar(uploadedAvatarFixture{
				runtimeID:     runtimeID,
				agentName:     name,
				contentBase64: whitePixelPNG,
			}),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_file.avatar", plancheck.ResourceActionDestroyBeforeCreate),
				},
			},
			Check: resource.TestCheckResourceAttrPair("multica_agent.test", "avatar_url", "multica_file.avatar", "url"),
		},
		{
			// The server does not return the content, so the import has none
			// and the next plan adopts the configured content.
			ResourceName:            "multica_file.avatar",
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"content_base64"},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch,
	// and a plan after each step that was not empty.
}
