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
