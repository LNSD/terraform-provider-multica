package resources_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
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
	name := testName("file")
	steps := []resource.TestStep{
		{
			Config: agentWithUploadedAvatar(uploadedAvatarFixture{
				runtimeID:     runtimeID,
				agentName:     name,
				contentBase64: blackPixelPNG,
			}),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_file.avatar", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_file.avatar", tfjsonpath.New("content_type"), knownvalue.StringExact("image/png")),
				statecheck.CompareValuePairs("multica_agent.test", tfjsonpath.New("avatar_url"), "multica_file.avatar", tfjsonpath.New("url"), compare.ValuesSame()),
			},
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
			ConfigStateChecks: []statecheck.StateCheck{statecheck.CompareValuePairs("multica_agent.test", tfjsonpath.New("avatar_url"), "multica_file.avatar", tfjsonpath.New("url"), compare.ValuesSame())},
		},
		{
			// The server does not return the content, so the import has none
			// and the next plan adopts the configured content.
			ResourceName:            "multica_file.avatar",
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"content_base64"},
		},
		{
			// The import has no content, so the plan writes the configured one.
			ResourceName:       "multica_file.avatar",
			ImportState:        true,
			ImportStateKind:    resource.ImportBlockWithResourceIdentity,
			ExpectNonEmptyPlan: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkFileDestroyed(t),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch,
	// and a plan after each step that was not empty.
}

// getFile is the lookup checkDestroyed runs for multica_file.
func getFile(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Files.Get(ctx, client.FileID(id))
	return err
}

// checkFileDestroyed is the CheckDestroy of every multica_file test.
func checkFileDestroyed(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return checkDestroyed(t, "multica_file", getFile)
}
