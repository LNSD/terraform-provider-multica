package resources_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// runtimeProfileServer is a fake Multica API that serves one runtime
// profile and keeps the body of the last update it received.
type runtimeProfileServer struct {
	mutex      sync.Mutex
	profile    map[string]any
	lastUpdate map[string]any
}

func newRuntimeProfileServer(t *testing.T) *runtimeProfileServer {
	t.Helper()
	fake := &runtimeProfileServer{}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	t.Setenv("MULTICA_SERVER_URL", server.URL)
	t.Setenv("MULTICA_TOKEN", "mul_test")
	t.Setenv("MULTICA_WORKSPACE", "f51e759f-3104-4e9c-8d9c-15d12aef3087")
	return fake
}

func (f *runtimeProfileServer) serve(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := map[string]any{}
	// A GET or DELETE has no body; an empty map is what the handlers expect then.
	_ = json.NewDecoder(r.Body).Decode(&body)

	switch {
	case r.URL.Path == "/api/config":
		_, _ = w.Write([]byte(`{"server_version":"v0.14.1"}`))
	case strings.Contains(r.URL.Path, "/runtime-profiles"):
		switch r.Method {
		case http.MethodPost:
			f.profile = body
			f.profile["id"] = "p0000000-0000-4000-8000-000000000001"
			f.profile["protocol_family"] = "claude"
		case http.MethodPatch:
			f.lastUpdate = body
			for key, value := range body {
				f.profile[key] = value
			}
		}
		_ = json.NewEncoder(w).Encode(f.profile)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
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

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: runtimeProfileConfig("")},
			{
				PreConfig: func() { fake.setFixedArgs("--verbose") },
				Config:    runtimeProfileConfig(""),
				PlanOnly:  true,
			},
		},
	})
}

func TestRuntimeProfileUpdate_WithFixedArgsUnset_SendsNoFixedArgs(t *testing.T) {
	//* Given
	fake := newRuntimeProfileServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: runtimeProfileConfig("")},
			{
				PreConfig: func() { fake.setFixedArgs("--verbose") },
				Config:    runtimeProfileConfig(`description = "changed"`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("--verbose")})),
				},
			},
		},
	})

	//* Then
	if _, sent := fake.lastUpdate["fixed_args"]; sent {
		t.Errorf("update request = %v, want no fixed_args field", fake.lastUpdate)
	}
}

func TestRuntimeProfileUpdate_WithFixedArgsEmpty_RemovesArgsSetOutsideTerraform(t *testing.T) {
	//* Given
	fake := newRuntimeProfileServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: runtimeProfileConfig("fixed_args = []")},
			{
				PreConfig: func() { fake.setFixedArgs("--verbose") },
				Config:    runtimeProfileConfig("fixed_args = []"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("multica_runtime_profile.test", tfjsonpath.New("fixed_args"), knownvalue.ListSizeExact(0)),
				},
			},
		},
	})

	//* Then
	if args, ok := fake.lastUpdate["fixed_args"].([]any); !ok || len(args) != 0 {
		t.Errorf("update request = %v, want fixed_args = []", fake.lastUpdate)
	}
}
