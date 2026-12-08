//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"path"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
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

// checkSquadAvatarKept checks that the squad still has an avatar on the
// server.
func checkSquadAvatarKept(cli *multicacli.CLI) resource.TestCheckFunc {
	expect := func(squad multicacli.Squad) []testlib.Field {
		hasAvatar := testlib.Optional(squad.AvatarURL) != ""
		return []testlib.Field{
			{Name: "has avatar_url", Got: fmt.Sprint(hasAvatar), Want: "true"},
		}
	}
	return testlib.CheckServerState("multica_squad.test", cli.SquadGet, expect)
}

func TestSquad_SetChangeUnsetAvatar_ServerMatchesConfig(t *testing.T) {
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
			// Removing avatar_url stops managing it: the squad keeps the
			// picture, though its multica_file is destroyed.
			Config: squadAvatarConfig(""),
			Check:  checkSquadAvatarKept(cli),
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

// squadNameOnlyConfig declares a squad that sets only its name and leader,
// so every other attribute is unmanaged.
func squadNameOnlyConfig(name string) string {
	return fmt.Sprintf(`
resource "multica_agent" "leader" {
  name       = "e2e-squad-unmanaged-leader"
  runtime_id = %q
}

resource "multica_squad" "test" {
  name      = %q
  leader_id = multica_agent.leader.id
}
`, os.Getenv(e2eRuntimeEnv), name)
}

// squadAvatarSetInMultica is the avatar editSquadInMultica sets.
const squadAvatarSetInMultica = "https://example.com/squad-avatar.png"

// editSquadInMultica changes, through the CLI, every attribute the
// configuration leaves unset, as a user would in the UI.
func editSquadInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		id := state.RootModule().Resources["multica_squad.test"].Primary.ID
		_, err := cli.SquadUpdate(context.Background(), id,
			"--description", "set in the UI",
			"--instructions", "instructions set in the UI",
			"--handoff-mode", "direct",
			"--avatar-url", squadAvatarSetInMultica,
		)
		return err
	}
}

// expectSquadEditsKept expects the server to keep what editSquadInMultica set.
func expectSquadEditsKept(squad multicacli.Squad) []testlib.Field {
	return []testlib.Field{
		{Name: "name", Got: squad.Name, Want: "e2e-squad-unmanaged-renamed"},
		{Name: "description", Got: squad.Description, Want: "set in the UI"},
		{Name: "instructions", Got: squad.Instructions, Want: "instructions set in the UI"},
		{Name: "handoff_mode", Got: squad.HandoffMode, Want: "direct"},
		{Name: "avatar_url", Got: testlib.Optional(squad.AvatarURL), Want: squadAvatarSetInMultica},
	}
}

func TestSquad_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: squadNameOnlyConfig("e2e-squad-unmanaged"),
			Check:  editSquadInMultica(cli),
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config: squadNameOnlyConfig("e2e-squad-unmanaged-renamed"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("multica_squad.test", plancheck.ResourceActionUpdate),
				},
			},
			Check: testlib.CheckServerState("multica_squad.test", cli.SquadGet, expectSquadEditsKept),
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
