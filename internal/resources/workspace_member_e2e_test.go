package resources_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func workspaceMemberConfig(email, role, projects string) string {
	return fmt.Sprintf(`
resource "multica_project" "test" {
  title = %q
}

resource "multica_workspace_member" "test" {
  email       = %q
  role        = %q
  project_ids = %s
}
`, multicatest.Name("guest-project"), email, role, projects)
}

func TestAccWorkspaceMember_InviteAcceptChangeRemove_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	email := multicatest.Name("member") + "@example.com"
	address := "multica_workspace_member.test"
	var invitationID string
	invited := multicatest.NewState("invited")
	reinviting := multicatest.NewPlan("reinviting")
	reinvited := multicatest.NewState("reinvited")
	accepting := multicatest.NewPlan("accepting")
	accepted := multicatest.NewState("accepted")
	guest := multicatest.NewState("made guest")
	member := multicatest.NewState("made member")
	steps := []resource.TestStep{
		{Config: workspaceMemberConfig(email, "member", "null"), ConfigStateChecks: []statecheck.StateCheck{invited.Record()}},
		{
			// An invitation cannot be changed, so it is sent again.
			Config:           workspaceMemberConfig(email, "admin", "null"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{reinviting.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{
				reinvited.Record(),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("invitation_id"), captureString{into: &invitationID}),
			},
		},
		{
			ResourceName:                         address,
			ImportState:                          true,
			ImportStateId:                        email,
			ImportStateVerify:                    true,
			ImportStateVerifyIdentifierAttribute: "email",
		},
		{ResourceName: address, ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
		{
			// Accepting is the person's step, outside the provider. The
			// refresh then finds a member, and the plan stays empty.
			PreConfig:         func() { acceptInvitation(t, email, invitationID) },
			Config:            workspaceMemberConfig(email, "admin", "null"),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{accepting.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{accepted.Record()},
		},
		{
			Config:            workspaceMemberConfig(email, "guest", "[multica_project.test.id]"),
			ConfigStateChecks: []statecheck.StateCheck{guest.Record()},
		},
		{Config: workspaceMemberConfig(email, "member", "null"), ConfigStateChecks: []statecheck.StateCheck{member.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	invited.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("status"), knownvalue.StringExact("invited")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("member_id"), knownvalue.Null()),
	)
	reinviting.Check(t, plancheck.ExpectResourceAction(address, plancheck.ResourceActionReplace))
	reinvited.Check(t, statecheck.ExpectKnownValue(address, tfjsonpath.New("role"), knownvalue.StringExact("admin")))
	accepting.Check(t, plancheck.ExpectEmptyPlan())
	accepted.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("status"), knownvalue.StringExact("member")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("member_id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("invitation_id"), knownvalue.Null()),
	)
	guest.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("role"), knownvalue.StringExact("guest")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("project_ids"), knownvalue.SetSizeExact(1)),
	)
	member.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("role"), knownvalue.StringExact("member")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("project_ids"), knownvalue.Null()),
	)
	// The resource has no id of its own; a new membership would have a new ID.
	sameMembership := statecheck.CompareValue(compare.ValuesSame())
	for _, joined := range []*multicatest.State{accepted, guest, member} {
		joined.Check(t, sameMembership.AddStateValue(address, tfjsonpath.New("member_id")))
	}
	assertNotInWorkspace(t, email)
}

func TestAccWorkspaceMember_InvitationRevokedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	email := multicatest.Name("member-revoked") + "@example.com"
	vanished := newRecreation("multica_workspace_member.test")
	steps := vanished.steps(t, workspaceMemberConfig(email, "member", "null"),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.WorkspaceMembers.RevokeInvitation(ctx, client.InvitationID(attribute("invitation_id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertNotInWorkspace(t, email)
}

func TestAccWorkspaceMember_Query_FindsInvitation(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	email := multicatest.Name("member-query") + "@example.com"
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_workspace_member" "test" {
  email = %q
  role  = "member"
}
`, email),
		},
		queryStep("multica_workspace_member", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_workspace_member", map[string]knownvalue.Check{"email": knownvalue.StringExact(email)})...)
	assertNotInWorkspace(t, email)
}

// assertNotInWorkspace fails t while email is a member of the workspace or
// has a pending invitation, after resource.Test has destroyed them.
func assertNotInWorkspace(t *testing.T, email string) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	members, err := multicaClient.WorkspaceMembers.List(t.Context())
	if err != nil {
		t.Fatalf("WorkspaceMembers.List() error = %v", err)
	}
	for _, member := range members {
		if member.Email == email {
			t.Errorf("%s is still a member after destroy", email)
		}
	}
	invitations, err := multicaClient.WorkspaceMembers.ListInvitations(t.Context())
	if err != nil {
		t.Fatalf("WorkspaceMembers.ListInvitations() error = %v", err)
	}
	for _, invitation := range invitations {
		if invitation.InviteeEmail == email {
			t.Errorf("%s is still invited after destroy", email)
		}
	}
}

// acceptInvitation signs in as email and accepts the invitation as that
// person.
func acceptInvitation(t *testing.T, email, invitationID string) {
	t.Helper()
	token := signIn(t.Context(), t, email)
	sendJSON(t.Context(), t, apiRequest{method: http.MethodPost, path: "/api/invitations/" + invitationID + "/accept", token: token}, nil)
}
