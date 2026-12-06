package client

import (
	"encoding/json"
	"testing"
)

func TestCreateAgentRequestMarshalJSON_WithPublicPermission_WritesModeAndTargets(t *testing.T) {
	//* Given
	permission := PublicPermission(WorkspaceTarget(), MemberTarget("m-1"))
	request := CreateAgentRequest{Name: "Bot", RuntimeID: "r-1", Permission: &permission}

	//* When
	body, err := json.Marshal(request)

	//* Then
	if err != nil {
		t.Fatalf("json.Marshal() error = %v, want nil", err)
	}
	want := `{"name":"Bot","runtime_id":"r-1","permission_mode":"public_to",` +
		`"invocation_targets":[{"target_type":"workspace","target_id":null},{"target_type":"member","target_id":"m-1"}]}`
	if string(body) != want {
		t.Errorf("json.Marshal() = %s, want %s", body, want)
	}
}

func TestUpdateAgentRequestMarshalJSON_WithNilPermission_WritesNeitherField(t *testing.T) {
	//* Given
	request := UpdateAgentRequest{}

	//* When
	body, err := json.Marshal(request)

	//* Then
	if err != nil {
		t.Fatalf("json.Marshal() error = %v, want nil", err)
	}
	if string(body) != "{}" {
		t.Errorf("json.Marshal() = %s, want {}", body)
	}
}

func TestInvocationTargetUnmarshalJSON_WithUnknownType_KeepsIt(t *testing.T) {
	//* Given
	body := []byte(`{"target_type":"guild","target_id":"g-1"}`)
	var target InvocationTarget

	//* When
	err := json.Unmarshal(body, &target)

	//* Then
	if err != nil {
		t.Fatalf("json.Unmarshal() error = %v, want nil", err)
	}
	if target.Type() != "guild" || target.ID() != "g-1" {
		t.Errorf("target = %s %q, want guild %q", target.Type(), target.ID(), "g-1")
	}
}
