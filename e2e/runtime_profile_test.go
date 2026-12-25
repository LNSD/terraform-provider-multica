//go:build e2e

package e2e

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// runtimeProfileNameOnlyConfig declares a runtime profile that leaves its
// description and enabled unset, so they are unmanaged.
func runtimeProfileNameOnlyConfig(displayName string) string {
	return fmt.Sprintf(`
resource "multica_runtime_profile" "test" {
  display_name = %q
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = "e2e"
}
`, displayName)
}

// editRuntimeProfileInMultica describes and disables the runtime profile *id
// through the CLI, as a user would in the UI.
func editRuntimeProfileInMultica(t *testing.T, cli *multicacli.CLI, id *string) func() {
	t.Helper()
	return func() {
		if err := cli.RuntimeProfileUpdate(t.Context(), *id, "--description", "set in the UI", "--enabled=false"); err != nil {
			t.Fatalf("editing multica_runtime_profile.test in Multica: %v", err)
		}
	}
}

// expectRuntimeProfileEditsKept expects the server to keep what
// editRuntimeProfileInMultica set.
func expectRuntimeProfileEditsKept(profile multicacli.RuntimeProfile) []testlib.Field {
	return []testlib.Field{
		{Name: "display_name", Got: profile.DisplayName, Want: "e2e-unmanaged-runtime-profile-renamed"},
		{Name: "description", Got: testlib.Optional(profile.Description), Want: "set in the UI"},
		{Name: "enabled", Got: fmt.Sprint(profile.Enabled), Want: "false"},
	}
}

func TestRuntimeProfile_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var id string
	final := multicatest.NewState("renamed")
	renaming := multicatest.NewPlan("renaming")
	renamed := testlib.NewSnapshot[multicacli.RuntimeProfile]("renamed")
	steps := []resource.TestStep{
		{
			Config:            runtimeProfileNameOnlyConfig("e2e-unmanaged-runtime-profile"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureID("multica_runtime_profile.test", &id)},
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			PreConfig:         editRuntimeProfileInMultica(t, cli, &id),
			Config:            runtimeProfileNameOnlyConfig("e2e-unmanaged-runtime-profile-renamed"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{renaming.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{renamed.Record("multica_runtime_profile.test", cli.RuntimeProfileGet), final.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	renaming.Check(t, expectUpdateInPlace("multica_runtime_profile.test")...)
	renamed.Check(t, expectRuntimeProfileEditsKept)
	testlib.AssertDestroyed(t, final, "multica_runtime_profile", cli.RuntimeProfileGet)
}
