//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/e2e/testlib"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func workspaceMemberConfig(email, role string) string {
	return fmt.Sprintf(`
resource "multica_workspace_member" "test" {
  email = %q
  role  = %q
}
`, email, role)
}

func TestWorkspaceMember_AcceptChangeRoleDestroy_ServerMatchesConfig(t *testing.T) {
	//* Given
	cli := newCLI(t)
	email := "e2e-member@example.com"
	var invitationID string
	accepted := testlib.NewSnapshot[string]("accepted")
	demoted := testlib.NewSnapshot[string]("demoted")
	steps := []resource.TestStep{
		{
			Config:            workspaceMemberConfig(email, "admin"),
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureAttribute("multica_workspace_member.test", "invitation_id", &invitationID)},
		},
		{
			// The person accepts in Multica; the provider only reads it.
			PreConfig:         acceptInvitationInMultica(t, email, &invitationID),
			Config:            workspaceMemberConfig(email, "admin"),
			ConfigStateChecks: []statecheck.StateCheck{accepted.RecordFunc(readMemberRole(cli, email))},
		},
		{
			Config:            workspaceMemberConfig(email, "member"),
			ConfigStateChecks: []statecheck.StateCheck{demoted.RecordFunc(readMemberRole(cli, email))},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	accepted.Check(t, expectMemberRole(email, "admin"))
	demoted.Check(t, expectMemberRole(email, "member"))
	if err := testlib.Eventually(t.Context(), memberHasRole(cli, email, "")); err != nil {
		t.Errorf("after destroy: %v", err)
	}
}

// readMemberRole reads, through the CLI, the role of email,
// or "" when it is not a member.
func readMemberRole(cli *multicacli.CLI, email string) func(context.Context, *tfjson.State) (string, error) {
	return func(ctx context.Context, _ *tfjson.State) (string, error) {
		members, err := cli.WorkspaceMemberList(ctx)
		if err != nil {
			return "", err
		}
		for _, member := range members {
			if member.Email == email {
				return member.Role, nil
			}
		}
		return "", nil
	}
}

// expectMemberRole expects email to have role.
func expectMemberRole(email, role string) func(string) []testlib.Field {
	return func(got string) []testlib.Field {
		return []testlib.Field{{Name: "role of " + email, Got: got, Want: role}}
	}
}

// memberHasRole is a check for testlib.Eventually that fails until
// email has role, or is absent when role is "".
func memberHasRole(cli *multicacli.CLI, email, role string) func(context.Context) error {
	return func(ctx context.Context) error {
		got, err := readMemberRole(cli, email)(ctx, nil)
		if err != nil {
			return err
		}
		if got != role {
			return fmt.Errorf("role of %s on the server = %q, want %q", email, got, role)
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
		serverURL := os.Getenv(multicatest.EnvServerURL)
		session, err := signIn(ctx, serverURL, email)
		if err != nil {
			t.Fatalf("signing in as %s: %v", email, err)
		}
		if err := post(ctx, serverURL+"/api/invitations/"+*invitationID+"/accept", session, nil, nil); err != nil {
			t.Fatalf("accepting the invitation: %v", err)
		}
	}
}

// workspaceMemberWithProjectConfig declares a member next to a project.
// project_ids is unset: only a guest has it.
func workspaceMemberWithProjectConfig(email string) string {
	return workspaceMemberConfig(email, "member") + `
resource "multica_project" "test" {
  title = "e2e-guest-project"
}
`
}

// makeGuestInMultica makes the member *memberID a guest who sees the project
// *projectID, as a user would in the UI. The CLI cannot change a role, so
// this calls the API.
func makeGuestInMultica(t *testing.T, memberID, projectID *string) func() {
	t.Helper()
	return func() {
		url := os.Getenv(multicatest.EnvServerURL) + "/api/workspaces/" + os.Getenv(multicatest.EnvWorkspace) + "/members/" + *memberID
		body := map[string]any{"role": "guest", "project_ids": []string{*projectID}}
		err := multicatest.SendJSON(t.Context(), multicatest.APIRequest{
			Method:      http.MethodPatch,
			URL:         url,
			Token:       os.Getenv(multicatest.EnvToken),
			WorkspaceID: os.Getenv(multicatest.EnvWorkspace),
			Body:        body,
		}, nil)
		if err != nil {
			t.Fatalf("making the member a guest in Multica: %v", err)
		}
	}
}

// Unlike other resources, a workspace member has no attribute that is
// unmanaged when unset: project_ids follows role, which is required. So the
// next apply undoes the change instead of keeping it.
func TestWorkspaceMember_MadeGuestInMultica_MadeMemberAgainByApply(t *testing.T) {
	//* Given
	cli := newCLI(t)
	email := "e2e-guest@example.com"
	config := workspaceMemberWithProjectConfig(email)
	var invitationID, memberID, projectID string
	restoring := multicatest.NewPlan("restoring")
	restored := testlib.NewSnapshot[string]("restored")
	steps := []resource.TestStep{
		{
			Config:            config,
			ConfigStateChecks: []statecheck.StateCheck{testlib.CaptureAttribute("multica_workspace_member.test", "invitation_id", &invitationID)},
		},
		{
			PreConfig: acceptInvitationInMultica(t, email, &invitationID),
			Config:    config,
			ConfigStateChecks: []statecheck.StateCheck{
				testlib.CaptureAttribute("multica_workspace_member.test", "member_id", &memberID),
				testlib.CaptureID("multica_project.test", &projectID),
			},
		},
		{
			PreConfig:         makeGuestInMultica(t, &memberID, &projectID),
			Config:            config,
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{restoring.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{restored.RecordFunc(readMemberRole(cli, email))},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	restoring.Check(t, expectUpdateInPlace("multica_workspace_member.test")...)
	restored.Check(t, expectMemberRole(email, "member"))
	if err := testlib.Eventually(t.Context(), memberHasRole(cli, email, "")); err != nil {
		t.Errorf("after destroy: %v", err)
	}
}
