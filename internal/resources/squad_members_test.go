package resources_test

import (
	"maps"
	"net/http"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

const (
	squadLeader1 = "a0000000-0000-4000-8000-000000000001"
	squadLeader2 = "a0000000-0000-4000-8000-000000000002"
	squadOutside = "a0000000-0000-4000-8000-000000000003"
)

// squadServer is a fake Multica API serving one squad and its members.
type squadServer struct {
	mutex   sync.Mutex
	squad   map[string]any
	members []map[string]any
}

const (
	fakeSquadID   = "50000000-0000-4000-8000-000000000001"
	fakeSquadPath = "/api/squads/" + fakeSquadID
)

func newSquadServer(t *testing.T) *squadServer {
	t.Helper()
	fake := &squadServer{}
	server := startFakeMultica(t)
	server.Handle("POST /api/squads", fake.create)
	server.Handle("GET "+fakeSquadPath, fake.get)
	server.Handle("PUT "+fakeSquadPath, fake.update)
	server.AnswerJSON("DELETE "+fakeSquadPath, http.StatusNoContent, nil)
	server.Handle("GET "+fakeSquadPath+"/members", fake.listMembers)
	server.Handle("POST "+fakeSquadPath+"/members", fake.addMember)
	server.Handle("DELETE "+fakeSquadPath+"/members", fake.removeMember)
	server.AnswerJSON("PATCH "+fakeSquadPath+"/members/role", http.StatusNoContent, nil)
	return fake
}

func (f *squadServer) hasMember(id string) bool {
	for _, m := range f.members {
		if m["member_id"] == id {
			return true
		}
	}
	return false
}

func (f *squadServer) addOutside() {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.members = append(f.members, map[string]any{"member_type": "agent", "member_id": squadOutside, "role": ""})
}

func (f *squadServer) create(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := decodeBody(r)
	f.squad = body
	f.squad["id"] = fakeSquadID
	f.members = []map[string]any{{"member_type": "agent", "member_id": body["leader_id"], "role": ""}}
	writeJSON(w, f.squad)
}

func (f *squadServer) get(w http.ResponseWriter, _ *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	writeJSON(w, f.squad)
}

func (f *squadServer) update(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := decodeBody(r)
	maps.Copy(f.squad, body)
	// Upstream adds a new leader as a member and keeps the previous one.
	if leader, ok := body["leader_id"].(string); ok && !f.hasMember(leader) {
		f.members = append(f.members, map[string]any{"member_type": "agent", "member_id": leader, "role": ""})
	}
	writeJSON(w, f.squad)
}

func (f *squadServer) listMembers(w http.ResponseWriter, _ *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	writeJSON(w, f.members)
}

func (f *squadServer) addMember(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.members = append(f.members, decodeBody(r))
	w.WriteHeader(http.StatusNoContent)
}

func (f *squadServer) removeMember(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	removed := decodeBody(r)["member_id"]
	kept := []map[string]any{}
	for _, m := range f.members {
		if m["member_id"] != removed {
			kept = append(kept, m)
		}
	}
	f.members = kept
	w.WriteHeader(http.StatusNoContent)
}

func fakeSquadConfig(name, leader, members string) string {
	return `
resource "multica_squad" "test" {
  name                = "` + name + `"
  leader_id           = "` + leader + `"
  deletion_protection = false
  ` + members + `
}
`
}

func TestSquadPlan_WithMembersUnsetAndMemberAddedOutsideTerraform_PlansNoChange(t *testing.T) {
	//* Given
	fake := newSquadServer(t)
	config := fakeSquadConfig("s", squadLeader1, "")
	planned := multicatest.NewPlan("planned")
	steps := []resource.TestStep{
		{Config: config},
		{
			PreConfig:        fake.addOutside,
			Config:           config,
			PlanOnly:         true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{planned.Record()}},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	planned.Check(t, plancheck.ExpectEmptyPlan())
}

func TestSquadUpdate_WithMembersUnsetAndLeaderChanged_KeepsPreviousLeaderAsMember(t *testing.T) {
	//* Given
	newSquadServer(t)
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: fakeSquadConfig("s", squadLeader1, "")},
		{Config: fakeSquadConfig("s", squadLeader2, ""), ConfigStateChecks: []statecheck.StateCheck{updated.Record()}},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("multica_squad.test", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("id"), knownvalue.StringExact(squadLeader1)),
	)
}
