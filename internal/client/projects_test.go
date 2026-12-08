package client

import (
	"encoding/json"
	"testing"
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
