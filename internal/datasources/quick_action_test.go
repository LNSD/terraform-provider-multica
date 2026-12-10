package datasources

import (
	"testing"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

func TestQuickActionModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewQuickActionDataSource()

	//* When
	diags := readNullStateInto(t, object, &quickActionModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("quickActionModel does not match the schema: %v", diags)
	}
}

func TestQuickActionModel_WithNoAssigneeType_ReadsNull(t *testing.T) {
	//* Given
	input := client.QuickAction{}

	//* When
	got := newQuickActionModel(input)

	//* Then
	assertNull(t, "assignee_type", got.AssigneeType)
}

func TestQuickActionModel_WithNoAssigneeID_ReadsNull(t *testing.T) {
	//* Given
	input := client.QuickAction{}

	//* When
	got := newQuickActionModel(input)

	//* Then
	assertNull(t, "assignee_id", got.AssigneeID)
}
