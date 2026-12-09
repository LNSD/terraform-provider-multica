package resources_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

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
`, testName("guest-project"), email, role, projects)
}

func TestAccWorkspaceMember_InviteAcceptChangeRemove_ConvergesWithConfig(t *testing.T) {
	//* Given
	email := testName("member") + "@example.com"
	address := "multica_workspace_member.test"
	var invitationID string
	invited := multicatest.NewState("invited")
	reinviting := multicatest.NewPlan("reinviting")
	reinvited := multicatest.NewState("reinvited")
	accepting := multicatest.NewPlan("accepting")
	accepted := multicatest.NewState("accepted")
	guesting := multicatest.NewPlan("made guest")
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
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{guesting.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{guest.Record()},
		},
		{Config: workspaceMemberConfig(email, "member", "null"), ConfigStateChecks: []statecheck.StateCheck{member.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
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
	guesting.Check(t, plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate))
	guest.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("role"), knownvalue.StringExact("guest")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("project_ids"), knownvalue.SetSizeExact(1)),
	)
	member.Check(t,
		statecheck.ExpectKnownValue(address, tfjsonpath.New("role"), knownvalue.StringExact("member")),
		statecheck.ExpectKnownValue(address, tfjsonpath.New("project_ids"), knownvalue.Null()),
	)
	assertNotInWorkspace(t, email)
}

func TestAccWorkspaceMember_Query_FindsInvitation(t *testing.T) {
	//* Given
	email := testName("member-query") + "@example.com"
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
		ProtoV6ProviderFactories: testProviderFactories,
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

// testVerificationCode is the fixed sign-in code a server started with
// APP_ENV=test accepts.
const testVerificationCode = "888888"

// acceptInvitation signs in as email with the fixed code a test server
// accepts, and accepts the invitation as that person.
func acceptInvitation(t *testing.T, email, invitationID string) {
	t.Helper()
	ctx := t.Context()
	server := strings.TrimRight(os.Getenv(envServerURL), "/")

	postJSON(ctx, t, server+"/auth/send-code", "", map[string]string{"email": email}, nil)
	var session struct {
		Token string `json:"token"`
	}
	postJSON(ctx, t, server+"/auth/verify-code", "", map[string]string{"email": email, "code": testVerificationCode}, &session)
	postJSON(ctx, t, server+"/api/invitations/"+invitationID+"/accept", session.Token, nil, nil)
}

// postJSON sends body as JSON, with token as a bearer token when not "", and
// decodes the response into out when not nil. It fails t on any error.
func postJSON(ctx context.Context, t *testing.T, url, token string, body, out any) {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("encode %s request: %v", url, err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("build %s request: %v", url, err)
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		t.Fatalf("POST %s: HTTP %d", url, response.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(response.Body).Decode(out); err != nil {
			t.Fatalf("decode %s response: %v", url, err)
		}
	}
}
