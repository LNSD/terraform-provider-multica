//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

// Two 1x1 PNG images, one black and one white.
const (
	blackPixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAAAAAA6fptVAAAACklEQVR4nGNgAAAAAgABSK+kcQAAAABJRU5ErkJggg=="
	whitePixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAAAAAA6fptVAAAACklEQVR4nGP4DwABAQEANl9ngAAAAABJRU5ErkJggg=="
)

// squadAvatarConfig declares a squad led by a new agent, its avatar the
// upload of contentBase64, or no avatar when contentBase64 is empty.
func squadAvatarConfig(contentBase64 string) string {
	avatar, avatarLine := "", ""
	if contentBase64 != "" {
		avatar = fmt.Sprintf(`
resource "multica_file" "avatar" {
  filename       = "avatar.png"
  content_base64 = %q
}
`, contentBase64)
		avatarLine = "avatar_url = multica_file.avatar.url"
	}
	return fmt.Sprintf(`
resource "multica_agent" "leader" {
  name       = "e2e-squad-leader"
  runtime_id = %q
}
%s
resource "multica_squad" "test" {
  name      = "e2e-squad"
  leader_id = multica_agent.leader.id
  %s
}
`, os.Getenv(e2eRuntimeEnv), avatar, avatarLine)
}

// checkSquadAvatar checks that the squad's avatar on the server is the
// object multica_file.avatar uploaded. The server returns a private upload
// as a signed /api/avatars/ URL, so the object's file name, unique per
// upload, is what is compared.
func checkSquadAvatar(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		fileURL := state.RootModule().Resources["multica_file.avatar"].Primary.Attributes["url"]
		expect := func(squad multicacli.Squad) []testlib.Field {
			return []testlib.Field{
				{Name: "avatar_url file", Got: path.Base(testlib.Optional(squad.AvatarURL)), Want: path.Base(fileURL)},
			}
		}
		return testlib.CheckServerState("multica_squad.test", cli.SquadGet, expect)(state)
	}
}

// expectNoSquadAvatar expects the server to have no avatar for the squad.
func expectNoSquadAvatar(squad multicacli.Squad) []testlib.Field {
	return []testlib.Field{
		{Name: "avatar_url", Got: testlib.Optional(squad.AvatarURL), Want: ""},
	}
}

func TestSquad_SetChangeClearAvatar_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: squadAvatarConfig(blackPixelPNG),
			Check:  checkSquadAvatar(cli),
		},
		{
			// New content uploads a new file and points the squad at it.
			Config: squadAvatarConfig(whitePixelPNG),
			Check:  checkSquadAvatar(cli),
		},
		{
			// Removing avatar_url clears the avatar.
			Config: squadAvatarConfig(""),
			Check:  testlib.CheckServerState("multica_squad.test", cli.SquadGet, expectNoSquadAvatar),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}
