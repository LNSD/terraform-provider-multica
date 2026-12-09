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
	var invitationID string
	steps := []resource.TestStep{
		{
			Config: workspaceMemberConfig("admin"),
			Check: resource.TestCheckResourceAttrWith("multica_workspace_member.test", "invitation_id", func(value string) error {
				invitationID = value
				return nil
			}),
		},
		{
			// The person accepts in Multica; the provider only reads it.
			PreConfig: func() { acceptInvitation(t, workspaceMemberEmail, invitationID) },
			Config:    workspaceMemberConfig("admin"),
			Check:     checkMemberRole(cli, "admin"),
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

// acceptInvitation signs in as email and accepts the invitation as that
// person, which the provider cannot do.
func acceptInvitation(t *testing.T, email, invitationID string) {
	t.Helper()
	ctx := t.Context()
	serverURL := os.Getenv("MULTICA_SERVER_URL")
	if err := post(ctx, serverURL+"/auth/send-code", "", map[string]string{"email": email}, nil); err != nil {
		t.Fatal(err)
	}
	var session struct {
		Token string `json:"token"`
	}
	err := post(ctx, serverURL+"/auth/verify-code", "", map[string]string{"email": email, "code": verificationCode}, &session)
	if err != nil {
		t.Fatal(err)
	}
	if err := post(ctx, serverURL+"/api/invitations/"+invitationID+"/accept", session.Token, nil, nil); err != nil {
		t.Fatal(err)
	}
}
