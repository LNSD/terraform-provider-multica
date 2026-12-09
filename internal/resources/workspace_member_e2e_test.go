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
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func workspaceMemberConfig(email, role, projects string) string {
	return fmt.Sprintf(`
resource "multica_project" "test" {
  title = "tf-acc-guest-project"
}

resource "multica_workspace_member" "test" {
  email       = %q
  role        = %q
  project_ids = %s
}
`, email, role, projects)
}

func TestAccWorkspaceMember_InviteAcceptChangeRemove_ConvergesWithConfig(t *testing.T) {
	//* Given
	email := fmt.Sprintf("tf-acc-member-%d@example.com", os.Getpid())
	address := "multica_workspace_member.test"
	var invitationID string
	steps := []resource.TestStep{
		{
			Config: workspaceMemberConfig(email, "member", "null"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("status"), knownvalue.StringExact("invited")),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("member_id"), knownvalue.Null()),
			},
		},
		{
			// An invitation cannot be changed, so it is sent again.
			Config: workspaceMemberConfig(email, "admin", "null"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionReplace)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("role"), knownvalue.StringExact("admin")),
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
		{
			ResourceName:    address,
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
		{
			// Accepting is the person's step, outside the provider. The
			// refresh then finds a member, and the plan stays empty.
			PreConfig: func() { acceptInvitation(t, email, invitationID) },
			Config:    workspaceMemberConfig(email, "admin", "null"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("status"), knownvalue.StringExact("member")),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("member_id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("invitation_id"), knownvalue.Null()),
			},
		},
		{
			Config: workspaceMemberConfig(email, "guest", "[multica_project.test.id]"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("role"), knownvalue.StringExact("guest")),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("project_ids"), knownvalue.SetSizeExact(1)),
			},
		},
		{
			Config: workspaceMemberConfig(email, "member", "null"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(address, tfjsonpath.New("role"), knownvalue.StringExact("member")),
				statecheck.ExpectKnownValue(address, tfjsonpath.New("project_ids"), knownvalue.Null()),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		CheckDestroy:             checkNotInWorkspace(t, email),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccWorkspaceMember_Query_FindsInvitation(t *testing.T) {
	//* Given
	email := fmt.Sprintf("tf-acc-member-query-%d@example.com", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: fmt.Sprintf(`
resource "multica_workspace_member" "test" {
  email = %q
  role  = "member"
}
`, email),
		},
		queryFinds("multica_workspace_member", map[string]knownvalue.Check{"email": knownvalue.StringExact(email)}),
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		TerraformVersionChecks:   queryVersionChecks,
		CheckDestroy:             checkNotInWorkspace(t, email),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query step's checks and failed t on a mismatch.
}

// checkNotInWorkspace is a CheckDestroy that fails while email is a member
// of the workspace or has a pending invitation.
func checkNotInWorkspace(t *testing.T, email string) resource.TestCheckFunc {
	t.Helper()
	return func(_ *terraform.State) error {
		multicaClient, err := acceptanceClient()
		if err != nil {
			return err
		}
		members, err := multicaClient.WorkspaceMembers.List(t.Context())
		if err != nil {
			return err
		}
		for _, member := range members {
			if member.Email == email {
				return fmt.Errorf("%s is still a member after destroy", email)
			}
		}
		invitations, err := multicaClient.WorkspaceMembers.ListInvitations(t.Context())
		if err != nil {
			return err
		}
		for _, invitation := range invitations {
			if invitation.InviteeEmail == email {
				return fmt.Errorf("%s is still invited after destroy", email)
			}
		}
		return nil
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
	server := strings.TrimRight(os.Getenv("MULTICA_SERVER_URL"), "/")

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
