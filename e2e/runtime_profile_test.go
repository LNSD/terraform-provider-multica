//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

// runtimeProfileNameOnlyConfig declares a runtime profile that leaves its
// description unset, so it is unmanaged.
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

// editRuntimeProfileInMultica changes, through the CLI, the description the
// configuration leaves unset, as a user would in the UI.
func editRuntimeProfileInMultica(cli *multicacli.CLI) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		id, err := testlib.ResourceID(state, "multica_runtime_profile.test")
		if err != nil {
			return err
		}
		return cli.RuntimeProfileUpdate(context.Background(), id, "--description", "set in the UI")
	}
}

// expectRuntimeProfileEditsKept expects the server to keep what
// editRuntimeProfileInMultica set.
func expectRuntimeProfileEditsKept(profile multicacli.RuntimeProfile) []testlib.Field {
	return []testlib.Field{
		{Name: "display_name", Got: profile.DisplayName, Want: "e2e-unmanaged-runtime-profile-renamed"},
		{Name: "description", Got: testlib.Optional(profile.Description), Want: "set in the UI"},
	}
}

func TestRuntimeProfile_UnsetAttributesChangedInMultica_KeptByUnrelatedApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	steps := []resource.TestStep{
		{
			Config: runtimeProfileNameOnlyConfig("e2e-unmanaged-runtime-profile"),
			Check:  editRuntimeProfileInMultica(cli),
		},
		{
			// Renaming is an update in place, which must not send the
			// attributes the configuration leaves unset.
			Config:           runtimeProfileNameOnlyConfig("e2e-unmanaged-runtime-profile-renamed"),
			ConfigPlanChecks: expectUpdateInPlace("multica_runtime_profile.test"),
			Check:            testlib.CheckServerState("multica_runtime_profile.test", cli.RuntimeProfileGet, expectRuntimeProfileEditsKept),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
		CheckDestroy:             testlib.CheckDestroyed("multica_runtime_profile", cli.RuntimeProfileGet),
	})

	//* Then
	// resource.Test has run every step's Check and CheckDestroy, and failed t
	// on a mismatch.
}
