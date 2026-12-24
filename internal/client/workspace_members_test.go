package client

import (
	"net/http"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestWorkspaceMembersSetProjects_WithNilSlice_SendsEmptyList(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/workspaces/ws-1/members/m-1/projects", http.StatusOK, Member{ID: "m-1"})
	c := newClient(t, server.URL)
	var projectIDs []ProjectID

	//* When
	_, err := c.WorkspaceMembers.SetProjects(t.Context(), MembershipID("m-1"), projectIDs)

	//* Then
	if err != nil {
		t.Fatalf("WorkspaceMembers.SetProjects() error = %v, want nil", err)
	}
	if body := string(server.Requests()[0].Body); body != `{"project_ids":[]}` {
		t.Errorf("request body = %s, want {\"project_ids\":[]}", body)
	}
}

func TestWorkspaceMembersSetProjects_WithProjects_SendsThem(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("PUT /api/workspaces/ws-1/members/m-1/projects", http.StatusOK, Member{ID: "m-1"})
	c := newClient(t, server.URL)
	projectIDs := []ProjectID{"p-1"}

	//* When
	_, err := c.WorkspaceMembers.SetProjects(t.Context(), MembershipID("m-1"), projectIDs)

	//* Then
	if err != nil {
		t.Fatalf("WorkspaceMembers.SetProjects() error = %v, want nil", err)
	}
	if body := string(server.Requests()[0].Body); body != `{"project_ids":["p-1"]}` {
		t.Errorf("request body = %s, want {\"project_ids\":[\"p-1\"]}", body)
	}
}

func TestWorkspaceMembersListInvitations_WithClient_AsksForGuests(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/workspaces/ws-1/invitations", http.StatusOK, []Invitation{{ID: "i-1", Role: RoleGuest}})
	c := newClient(t, server.URL)

	//* When
	_, err := c.WorkspaceMembers.ListInvitations(t.Context())

	//* Then
	if err != nil {
		t.Fatalf("WorkspaceMembers.ListInvitations() error = %v, want nil", err)
	}
	if got := server.Requests()[0].Header.Get("X-Client-Capabilities"); got != "workspace-guests-v1" {
		t.Errorf("X-Client-Capabilities = %q, want workspace-guests-v1, without which the server hides guest invitations", got)
	}
}

func TestWorkspaceMembersListWithoutGuests_WithClient_DoesNotAskForGuests(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/workspaces/ws-1/members", http.StatusOK, []Member{{ID: "m-1", Role: RoleMember}})
	c := newClient(t, server.URL)

	//* When
	_, err := c.WorkspaceMembers.ListWithoutGuests(t.Context())

	//* Then
	if err != nil {
		t.Fatalf("WorkspaceMembers.ListWithoutGuests() error = %v, want nil", err)
	}
	if got := server.Requests()[0].Header.Values("X-Client-Capabilities"); len(got) != 0 {
		t.Errorf("X-Client-Capabilities = %q, want no header, so the server leaves guests out", got)
	}
}

func TestWorkspaceMembersInvite_WithGuest_SendsProjects(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("POST /api/workspaces/ws-1/members", http.StatusCreated, Invitation{ID: "i-1"})
	c := newClient(t, server.URL)
	request := CreateInvitationRequest{Email: "guest@example.com", Role: RoleGuest, ProjectIDs: []ProjectID{"p-1"}}

	//* When
	_, err := c.WorkspaceMembers.Invite(t.Context(), request)

	//* Then
	if err != nil {
		t.Fatalf("WorkspaceMembers.Invite() error = %v, want nil", err)
	}
	want := `{"email":"guest@example.com","role":"guest","project_ids":["p-1"]}`
	if body := string(server.Requests()[0].Body); body != want {
		t.Errorf("request body = %s, want %s", body, want)
	}
}
