package client

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestUpdateProjectRequest_OnlyTitle_SendsOnlyTitle(t *testing.T) {
	//* Given
	title := "renamed"
	request := UpdateProjectRequest{Title: &title}

	//* When
	body, err := json.Marshal(request)

	//* Then
	if err != nil {
		t.Fatalf("json.Marshal() error = %v, want nil", err)
	}
	if string(body) != `{"title":"renamed"}` {
		t.Errorf("body = %s, want only the title, so the server keeps every other field", body)
	}
}

func TestUpdateProjectRequest_ClearLead_SendsNullLead(t *testing.T) {
	//* Given
	title := "renamed"
	request := UpdateProjectRequest{Title: &title, ClearLead: true}

	//* When
	body, err := json.Marshal(request)

	//* Then
	if err != nil {
		t.Fatalf("json.Marshal() error = %v, want nil", err)
	}
	if string(body) != `{"title":"renamed","lead_type":null,"lead_id":null}` {
		t.Errorf("body = %s, want lead_type and lead_id as null, the only value that removes the lead", body)
	}
}

func TestProjectsRemoveMember_WithMember_DeletesThatMember(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("DELETE /api/projects/p-1/members/u-2", http.StatusNoContent, nil)
	c := newClient(t, server.URL)

	//* When
	err := c.Projects.RemoveMember(t.Context(), ProjectID("p-1"), MemberID("u-2"))

	//* Then
	if err != nil {
		t.Fatalf("Projects.RemoveMember() error = %v, want nil from DELETE /api/projects/p-1/members/u-2", err)
	}
}

func TestProjectsSetWorkflow_WithStatusMapping_SendsIt(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("POST /api/projects/p-1/workflow", http.StatusOK, map[string]Project{"project": {ID: "p-1"}})
	c := newClient(t, server.URL)
	workflowID := IssueWorkflowID("w-1")
	request := SetProjectWorkflowRequest{WorkflowID: &workflowID, StatusMapping: map[string]string{"qa": "done"}}

	//* When
	_, err := c.Projects.SetWorkflow(t.Context(), ProjectID("p-1"), request)

	//* Then
	if err != nil {
		t.Fatalf("Projects.SetWorkflow() error = %v, want nil", err)
	}
	want := `{"workflow_id":"w-1","status_mapping":{"qa":"done"}}`
	if body := string(server.Requests()[0].Body); body != want {
		t.Errorf("request body = %s, want %s", body, want)
	}
}
