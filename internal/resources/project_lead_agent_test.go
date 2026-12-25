package resources_test

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestProjectPlan_LeadAgentWithFeatureFlagOff_FailsAndWritesNothing(t *testing.T) {
	//* Given
	server := startFakeWithFlagOff(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_project" "test" {
  title         = "never created"
  lead_agent_id = "a0000000-0000-4000-8000-000000000001"
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`(?s)lead_agent_id needs the server's multica_v1.*FF_MULTICA_V1=true`))
	assertNoWrites(t, server)
}

func TestProjectPlan_CheckinEnabledWithFeatureFlagOff_FailsPlan(t *testing.T) {
	//* Given
	startFakeWithFlagOff(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_project" "test" {
  title           = "never created"
  checkin_enabled = true
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`checkin_enabled\s+needs\s+the\s+server's\s+multica_v1`))
}

func TestProjectPlan_CheckinIntervalWithFeatureFlagOff_FailsPlan(t *testing.T) {
	//* Given
	startFakeWithFlagOff(t)
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_project" "test" {
  title                    = "never created"
  checkin_interval_seconds = 3600
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`checkin_interval_seconds\s+needs\s+the\s+server's\s+multica_v1`))
}

// startFakeWithFlagOff starts a fake Multica API whose workspace has the
// multica_v1 feature flag off.
func startFakeWithFlagOff(t *testing.T) *multicatest.Server {
	t.Helper()
	server := startFakeMultica(t)
	server.AnswerJSON("GET /api/workspaces/"+fakeWorkspaceID, http.StatusOK,
		client.Workspace{FeatureFlags: map[string]bool{client.FeatureMulticaV1: false}})
	return server
}

// assertNoWrites fails t when server received anything but a GET.
func assertNoWrites(t *testing.T, server *multicatest.Server) {
	t.Helper()
	for _, request := range server.Requests() {
		if request.Method != http.MethodGet {
			t.Errorf("request = %s %s, want no write", request.Method, request.Path)
		}
	}
}

func TestProjectPlan_CheckinWithoutLeadAgent_FailsPlan(t *testing.T) {
	//* Given
	server := startFakeMultica(t)
	server.AnswerJSON("GET /api/workspaces/"+fakeWorkspaceID, http.StatusOK,
		client.Workspace{FeatureFlags: map[string]bool{client.FeatureMulticaV1: true}})
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_project" "test" {
  title           = "never created"
  checkin_enabled = true
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`Check-in needs a Lead Agent`))
}
