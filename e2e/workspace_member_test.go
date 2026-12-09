//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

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
	steps := []resource.TestStep{
		{
			Config: workspaceMemberConfig("admin"),
			Check:  acceptInvitationInMultica(workspaceMemberEmail),
		},
		{
			// The person accepted in Multica; the provider only reads it.
			Config: workspaceMemberConfig("admin"),
			Check:  checkMemberRole(cli, "admin"),
		},
		{
			Config: workspaceMemberConfig("member"),
			Check:  checkMemberRole(cli, "member"),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		CheckDestroy:             checkMemberRole(cli, ""),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's checks and failed t on a mismatch.
}

// checkMemberRole polls the CLI's member list until workspaceMemberEmail has
// role, or is absent when role is "".
func checkMemberRole(cli *multicacli.CLI, role string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		return testlib.Eventually(func(ctx context.Context) error {
			members, err := cli.WorkspaceMemberList(ctx)
			if err != nil {
				return err
			}
			got := ""
			for _, member := range members {
				if member.Email == workspaceMemberEmail {
					got = member.Role
				}
			}
			if got != role {
				return fmt.Errorf("role of %s on the server = %q, want %q", workspaceMemberEmail, got, role)
			}
			return nil
		})
	}
}

// acceptInvitationInMultica signs in as email and accepts the invitation of
// multica_workspace_member.test as that person, which the provider cannot
// do.
func acceptInvitationInMultica(email string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		invitationID, err := testlib.Attribute(state, "multica_workspace_member.test", "invitation_id")
		if err != nil {
			return err
		}
		ctx := context.Background()
		serverURL := os.Getenv("MULTICA_SERVER_URL")
		session, err := signIn(ctx, serverURL, email)
		if err != nil {
			return err
		}
		return post(ctx, serverURL+"/api/invitations/"+invitationID+"/accept", session, nil, nil)
	}
}
