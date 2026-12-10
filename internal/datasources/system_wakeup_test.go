package datasources

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestSystemWakeupModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSystemWakeupDataSource()

	//* When
	diags := readNullStateInto(t, object, &systemWakeupModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("systemWakeupModel does not match the schema: %v", diags)
	}
}

func TestSystemWakeupModel_WithNoInstruction_ReadsNull(t *testing.T) {
	//* Given
	input := client.SystemWakeup{}

	//* When
	got := newSystemWakeupModel(input)

	//* Then
	assertNull(t, "instruction", got.Instruction)
}
