package resources_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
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

func newSquadServer(t *testing.T) *squadServer {
	t.Helper()
	fake := &squadServer{}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	t.Setenv("MULTICA_SERVER_URL", server.URL)
	t.Setenv("MULTICA_TOKEN", "mul_test")
	t.Setenv("MULTICA_WORKSPACE", "f51e759f-3104-4e9c-8d9c-15d12aef3087")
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

func (f *squadServer) serve(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	p := r.URL.Path
	switch {
	case p == "/api/config":
		_, _ = w.Write([]byte(`{"server_version":"v0.14.1"}`))
	case strings.HasSuffix(p, "/members") || strings.HasSuffix(p, "/members/role"):
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(f.members)
			return
		case http.MethodPost:
			f.members = append(f.members, body)
		case http.MethodDelete:
			kept := []map[string]any{}
			for _, m := range f.members {
				if m["member_id"] != body["member_id"] {
					kept = append(kept, m)
				}
			}
			f.members = kept
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && p == "/api/squads":
		f.squad = body
		f.squad["id"] = "50000000-0000-4000-8000-000000000001"
		f.members = []map[string]any{{"member_type": "agent", "member_id": body["leader_id"], "role": ""}}
		_ = json.NewEncoder(w).Encode(f.squad)
	case strings.HasPrefix(p, "/api/squads/"):
		if r.Method == http.MethodPut {
			for k, v := range body {
				f.squad[k] = v
			}
			// Upstream adds a new leader as a member and keeps the previous one.
			if leader, ok := body["leader_id"].(string); ok && !f.hasMember(leader) {
				f.members = append(f.members, map[string]any{"member_type": "agent", "member_id": leader, "role": ""})
			}
		}
		_ = json.NewEncoder(w).Encode(f.squad)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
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
	fake := newSquadServer(t)
	config := fakeSquadConfig("s", squadLeader1, "")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{PreConfig: fake.addOutside, Config: config, PlanOnly: true},
		},
	})
}

func TestSquadUpdate_WithMembersUnsetAndLeaderChanged_KeepsPreviousLeaderAsMember(t *testing.T) {
	newSquadServer(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: fakeSquadConfig("s", squadLeader1, "")},
			{
				Config: fakeSquadConfig("s", squadLeader2, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("multica_squad.test", "members.#", "1"),
					resource.TestCheckResourceAttr("multica_squad.test", "members.0.id", squadLeader1),
				),
			},
		},
	})
}
