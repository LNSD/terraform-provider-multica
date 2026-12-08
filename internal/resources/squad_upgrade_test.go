package resources_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// squadStateV010 is the state v0.1.0 wrote for a squad whose configuration
// sets only the name, the leader and one member without a role: it stored
// the defaults of description, instructions, handoff_mode and role.
const squadStateV010 = `{
  "id": "50000000-0000-4000-8000-000000000001",
  "name": "s",
  "description": "",
  "instructions": "",
  "handoff_mode": "leader",
  "leader_id": "a0000000-0000-4000-8000-000000000001",
  "avatar_url": null,
  "members": [{"type": "agent", "id": "a0000000-0000-4000-8000-000000000002", "role": ""}],
  "deletion_protection": false
}`

// squadConfigV010 is that configuration.
const squadConfigV010 = `{
  "id": null,
  "name": "s",
  "description": null,
  "instructions": null,
  "handoff_mode": null,
  "leader_id": "a0000000-0000-4000-8000-000000000001",
  "avatar_url": null,
  "members": [{"type": "agent", "id": "a0000000-0000-4000-8000-000000000002", "role": null}],
  "deletion_protection": null
}`

// squadProposedV010 is the new state Terraform proposes from that state and
// configuration: computed attributes left unset keep the state's value, and
// the members set is taken from the configuration.
const squadProposedV010 = `{
  "id": "50000000-0000-4000-8000-000000000001",
  "name": "s",
  "description": "",
  "instructions": "",
  "handoff_mode": "leader",
  "leader_id": "a0000000-0000-4000-8000-000000000001",
  "avatar_url": null,
  "members": [{"type": "agent", "id": "a0000000-0000-4000-8000-000000000002", "role": null}],
  "deletion_protection": false
}`

func TestSquadPlan_WithStateFromV010_PlansNoChange(t *testing.T) {
	//* Given
	ctx := context.Background()
	server, err := testProviderFactories["multica"]()
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	squadType := schemas.ResourceSchemas["multica_squad"].ValueType()

	//* When
	resp, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName:         "multica_squad",
		PriorState:       &tfprotov6.DynamicValue{JSON: []byte(squadStateV010)},
		Config:           &tfprotov6.DynamicValue{JSON: []byte(squadConfigV010)},
		ProposedNewState: &tfprotov6.DynamicValue{JSON: []byte(squadProposedV010)},
	})

	//* Then
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range resp.Diagnostics {
		t.Errorf("plan diagnostic: %s: %s", diagnostic.Summary, diagnostic.Detail)
	}
	planned, err := resp.PlannedState.Unmarshal(squadType)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := (&tfprotov6.DynamicValue{JSON: []byte(squadStateV010)}).Unmarshal(squadType)
	if err != nil {
		t.Fatal(err)
	}
	if !planned.Equal(prior) {
		diffs, _ := prior.Diff(planned)
		for _, diff := range diffs {
			t.Errorf("planned %s: %v, state from v0.1.0 holds %v", diff.Path, diff.Value2, diff.Value1)
		}
	}
	if len(resp.RequiresReplace) > 0 {
		t.Errorf("plan replaces the squad: %v", resp.RequiresReplace)
	}
}
