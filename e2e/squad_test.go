//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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

// squadAvatarSnapshot records, at the step it is in, the squad as the
// server holds it and the URL of the multica_file.avatar it should point at.
type squadAvatarSnapshot struct {
	squad   *testlib.Snapshot[multicacli.Squad]
	fileURL string
}

func newSquadAvatarSnapshot(step string) *squadAvatarSnapshot {
	return &squadAvatarSnapshot{squad: testlib.NewSnapshot[multicacli.Squad](step)}
}

// Record captures the avatar file's URL and reads the squad.
func (s *squadAvatarSnapshot) Record(cli *multicacli.CLI) []statecheck.StateCheck {
	return []statecheck.StateCheck{
		testlib.CaptureAttribute("multica_file.avatar", "url", &s.fileURL),
		s.squad.Record("multica_squad.test", cli.SquadGet),
	}
}

// checkSquadAvatar checks that the squad's avatar on the server is the
// object multica_file.avatar uploaded. The server returns a private upload
// as a signed /api/avatars/ URL, so the object's file name, unique per
// upload, is what is compared.
func (s *squadAvatarSnapshot) checkSquadAvatar(t *testing.T) {
	t.Helper()
	s.squad.Check(t, func(squad multicacli.Squad) []testlib.Field {
		return []testlib.Field{
			{Name: "avatar_url file", Got: path.Base(testlib.Optional(squad.AvatarURL)), Want: path.Base(s.fileURL)},
		}
	})
}

// expectSquadAvatarKept expects the squad to still have an avatar on the
// server.
func expectSquadAvatarKept(squad multicacli.Squad) []testlib.Field {
	hasAvatar := testlib.Optional(squad.AvatarURL) != ""
	return []testlib.Field{
		{Name: "has avatar_url", Got: fmt.Sprint(hasAvatar), Want: "true"},
	}
}

func TestSquad_SetChangeUnsetAvatar_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	set := newSquadAvatarSnapshot("set")
	changed := newSquadAvatarSnapshot("changed")
	unset := testlib.NewSnapshot[multicacli.Squad]("unset")
	steps := []resource.TestStep{
		{Config: squadAvatarConfig(blackPixelPNG), ConfigStateChecks: set.Record(cli)},
		{
			// New content uploads a new file and points the squad at it.
			Config:            squadAvatarConfig(whitePixelPNG),
			ConfigStateChecks: changed.Record(cli),
		},
		{
			// Removing avatar_url stops managing it: the squad keeps the
			// picture, though its multica_file is destroyed.
			Config:            squadAvatarConfig(""),
			ConfigStateChecks: []statecheck.StateCheck{unset.Record("multica_squad.test", cli.SquadGet)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the CLI still reads a deleted squad.
	set.checkSquadAvatar(t)
	changed.checkSquadAvatar(t)
	unset.Check(t, expectSquadAvatarKept)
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
// configuration leaves unset on the squad *id, as a user would in the UI.
func editSquadInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		_, err := cli.SquadUpdate(t.Context(), *id,
			"--description", "set in the UI",
			"--instructions", "instructions set in the UI",
			"--handoff-mode", "direct",
			"--avatar-url", squadAvatarSetInMultica,
		)
		if err != nil {
			t.Fatalf("editing the squad in Multica: %v", err)
		}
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
	var id string
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.Squad]("renamed")
	steps := []resource.TestStep{
		{
			Config:            squadNameOnlyConfig("e2e-squad-unmanaged"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_squad.test", &id)},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:         editSquadInMultica(t, cli, &id),
			Config:            squadNameOnlyConfig("e2e-squad-unmanaged-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_squad.test", cli.SquadGet)},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the CLI still reads a deleted squad.
	renaming.Check(t, expectUpdateInPlace("multica_squad.test")...)
	renamed.Check(t, expectSquadEditsKept)
}
