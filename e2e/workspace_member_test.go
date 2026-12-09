//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
)

const workspaceMemberEmail = "e2e-member@example.com"

func workspaceMemberConfig(role string) string {
	return fmt.Sprintf(`
resource "multica_workspace_member" "test" {
  email = %q
  role  = %q
}
`, workspaceMemberEmail, role)
}

func TestWorkspaceMember_AcceptChangeRoleDestroy_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	var invitationID string
	accepted := testlib.NewSnapshot[string]("accepted")
	demoted := testlib.NewSnapshot[string]("demoted")
	steps := []resource.TestStep{
		{
			Config:            workspaceMemberConfig("admin"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureAttribute("multica_workspace_member.test", "invitation_id", &invitationID)},
		},
		{
			// The person accepts in Multica; the provider only reads it.
			PreConfig:         acceptInvitationInMultica(t, workspaceMemberEmail, &invitationID),
			Config:            workspaceMemberConfig("admin"),
			ConfigStateChecks: []statecheck.StateCheck{accepted.RecordFunc(readMemberRole(cli))},
		},
		{
			Config:            workspaceMemberConfig("member"),
			ConfigStateChecks: []statecheck.StateCheck{demoted.RecordFunc(readMemberRole(cli))},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	accepted.Check(t, expectMemberRole("admin"))
	demoted.Check(t, expectMemberRole("member"))
	if err := testlib.Eventually(t.Context(), memberHasRole(cli, "")); err != nil {
		t.Errorf("after destroy: %v", err)
	}
}

// readMemberRole reads, through the CLI, the role of workspaceMemberEmail,
// or "" when it is not a member.
func readMemberRole(cli *multicacli.CLI) func(context.Context, *tfjson.State) (string, error) {
	return func(ctx context.Context, _ *tfjson.State) (string, error) {
		members, err := cli.WorkspaceMemberList(ctx)
		if err != nil {
			return "", err
		}
		for _, member := range members {
			if member.Email == workspaceMemberEmail {
				return member.Role, nil
			}
		}
		return "", nil
	}
}

// expectMemberRole expects workspaceMemberEmail to have role.
func expectMemberRole(role string) func(string) []testlib.Field {
	return func(got string) []testlib.Field {
		return []testlib.Field{{Name: "role of " + workspaceMemberEmail, Got: got, Want: role}}
	}
}

// memberHasRole is a check for testlib.Eventually that fails until
// workspaceMemberEmail has role, or is absent when role is "".
func memberHasRole(cli *multicacli.CLI, role string) func(context.Context) error {
	return func(ctx context.Context) error {
		got, err := readMemberRole(cli)(ctx, nil)
		if err != nil {
			return err
		}
		if got != role {
			return fmt.Errorf("role of %s on the server = %q, want %q", workspaceMemberEmail, got, role)
		}
		return nil
	}
}

// acceptInvitationInMultica signs in as email and accepts the invitation
// *invitationID as that person, which the provider cannot do.
func acceptInvitationInMultica(t *testing.T, email string, invitationID *string) func() {
	t.Helper()
	return func() {
		ctx := t.Context()
		serverURL := os.Getenv("MULTICA_SERVER_URL")
		session, err := signIn(ctx, serverURL, email)
		if err != nil {
			t.Fatalf("signing in as %s: %v", email, err)
		}
		if err := post(ctx, serverURL+"/api/invitations/"+*invitationID+"/accept", session, nil, nil); err != nil {
			t.Fatalf("accepting the invitation: %v", err)
		}
	}
}
