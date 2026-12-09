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

// runtimeProfileServer is a fake Multica API that serves one runtime
// profile and keeps the body of the last update it received.
type runtimeProfileServer struct {
	mutex      sync.Mutex
	profile    map[string]any
	lastUpdate map[string]any
}

const fakeRuntimeProfileID = "p0000000-0000-4000-8000-000000000001"

func newRuntimeProfileServer(t *testing.T) *runtimeProfileServer {
	t.Helper()
	fake := &runtimeProfileServer{}
	server := startFakeMultica(t)
	profiles := "/api/workspaces/" + fakeWorkspaceID + "/runtime-profiles"
	server.Handle("POST "+profiles, fake.create)
	server.Handle("GET "+profiles+"/"+fakeRuntimeProfileID, fake.get)
	server.Handle("PATCH "+profiles+"/"+fakeRuntimeProfileID, fake.update)
	server.AnswerJSON("DELETE "+profiles+"/"+fakeRuntimeProfileID, http.StatusNoContent, nil)
	return fake
}

func (f *runtimeProfileServer) create(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.profile = decodeBody(r)
	f.profile["id"] = fakeRuntimeProfileID
	f.profile["protocol_family"] = "claude"
	writeJSON(w, f.profile)
}

func (f *runtimeProfileServer) get(w http.ResponseWriter, _ *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	writeJSON(w, f.profile)
}

func (f *runtimeProfileServer) update(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := decodeBody(r)
	f.lastUpdate = body
	maps.Copy(f.profile, body)
	writeJSON(w, f.profile)
}

// lastUpdateField returns a field of the last update, and whether the update
// sent it.
func (f *runtimeProfileServer) lastUpdateField(key string) (any, bool) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	value, sent := f.lastUpdate[key]
	return value, sent
}

// setFixedArgs stands for arguments set in the UI.
func (f *runtimeProfileServer) setFixedArgs(args ...any) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.profile["fixed_args"] = args
}

// runtimeProfileConfig is a profile with extra, an HCL fragment.
func runtimeProfileConfig(extra string) string {
	return `
resource "multica_runtime_profile" "test" {
  display_name = "p"
  runtime_type = "claude"
  command_name = "claude"
  daemon_id    = "d"
  ` + extra + `
}
`
}

func TestRuntimeProfilePlan_WithFixedArgsUnsetAndArgsSetOutsideTerraform_PlansNoChange(t *testing.T) {
	//* Given
	fake := newRuntimeProfileServer(t)
	planned := multicatest.NewPlan("planned")
	steps := []resource.TestStep{
		{Config: runtimeProfileConfig("")},
		{
			PreConfig:        func() { fake.setFixedArgs("--verbose") },
			Config:           runtimeProfileConfig(""),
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

func TestRuntimeProfileUpdate_WithFixedArgsUnset_SendsNoFixedArgs(t *testing.T) {
	//* Given
	fake := newRuntimeProfileServer(t)
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: runtimeProfileConfig("")},
		{
			PreConfig:         func() { fake.setFixedArgs("--verbose") },
			Config:            runtimeProfileConfig(`description = "changed"`),
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("--verbose")})),
	)
	if value, sent := fake.lastUpdateField("fixed_args"); sent {
		t.Errorf("update sent fixed_args = %v, want no fixed_args field", value)
	}
}

func TestRuntimeProfileUpdate_WithFixedArgsEmpty_RemovesArgsSetOutsideTerraform(t *testing.T) {
	//* Given
	fake := newRuntimeProfileServer(t)
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: runtimeProfileConfig("fixed_args = []")},
		{
			PreConfig:         func() { fake.setFixedArgs("--verbose") },
			Config:            runtimeProfileConfig("fixed_args = []"),
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	updated.Check(t, statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListSizeExact(0)))
	value, _ := fake.lastUpdateField("fixed_args")
	if args, ok := value.([]any); !ok || len(args) != 0 {
		t.Errorf("update sent fixed_args = %v, want []", value)
	}
}
