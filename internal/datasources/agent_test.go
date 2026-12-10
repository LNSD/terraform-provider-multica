package datasources

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestAgentModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewAgentDataSource()

	//* When
	diags := readNullStateInto(t, object, &agentModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("agentModel does not match the schema: %v", diags)
	}
}

func TestAgentModel_WithNoDescription_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "description", got.Description)
}

func TestAgentModel_WithNoAvatarURL_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "avatar_url", got.AvatarURL)
}

func TestAgentModel_WithNoRuntimeID_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "runtime_id", got.RuntimeID)
}

func TestAgentModel_WithNoModel_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "model", got.Model)
}

func TestAgentModel_WithNoOwnerID_ReadsNull(t *testing.T) {
	//* Given
	input := client.Agent{}

	//* When
	got := newAgentModel(input)

	//* Then
	assertNull(t, "owner_id", got.OwnerID)
}
