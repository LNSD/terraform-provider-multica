package resources_test

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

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
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`(?s)lead_agent_id needs a server feature flag.*v0\.19\.2.*FF_MULTICA_V1=true\s+or\s+FF_NEW_PROJECT=true`))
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
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`checkin_enabled\s+needs\s+a\s+server\s+feature\s+flag`))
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
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`checkin_interval_seconds\s+needs\s+a\s+server\s+feature\s+flag`))
}

func TestProjectPlan_LeadAgentWithBothFeatureFlagsOff_FailsAndWritesNothing(t *testing.T) {
	//* Given
	server := startFakeWithFlags(t, map[string]bool{client.FeatureMulticaV1: false, client.FeatureNewProject: false})
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_project" "test" {
  title         = "never created"
  lead_agent_id = "a0000000-0000-4000-8000-000000000001"
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`lead_agent_id\s+needs\s+a\s+server\s+feature\s+flag`))
	assertNoWrites(t, server)
}

func TestProjectPlan_LeadAgentWithOnlyNewProjectFlagOn_PlansCreate(t *testing.T) {
	//* Given
	startFakeWithFlags(t, map[string]bool{client.FeatureMulticaV1: false, client.FeatureNewProject: true})
	planned := multicatest.NewPlan("planned")
	steps := []resource.TestStep{planOnlyStep(projectWithLeadAgent, planned)}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	planned.Check(t, plancheck.ExpectResourceAction("multica_project.test", plancheck.ResourceActionCreate))
}

func TestProjectPlan_LeadAgentWithOnlyMulticaV1FlagOn_PlansCreate(t *testing.T) {
	//* Given
	startFakeWithFlags(t, map[string]bool{client.FeatureMulticaV1: true})
	planned := multicatest.NewPlan("planned")
	steps := []resource.TestStep{planOnlyStep(projectWithLeadAgent, planned)}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	planned.Check(t, plancheck.ExpectResourceAction("multica_project.test", plancheck.ResourceActionCreate))
}

// projectWithLeadAgent sets every project attribute the server gates.
const projectWithLeadAgent = `
resource "multica_project" "test" {
  title                    = "only planned"
  lead_agent_id            = "a0000000-0000-4000-8000-000000000001"
  checkin_enabled          = true
  checkin_interval_seconds = 3600
}
`

// planOnlyStep plans config, which creates something, without applying it, and
// records the plan.
func planOnlyStep(config string, planned *multicatest.Plan) resource.TestStep {
	return resource.TestStep{
		Config:             config,
		PlanOnly:           true,
		ExpectNonEmptyPlan: true,
		ConfigPlanChecks:   resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{planned.Record()}},
	}
}

// startFakeWithFlagOff starts a fake Multica API whose workspace has the
// multica_v1 feature flag off and does not report new_project, as a default
// v0.17.4 server does. The key is spelled out to check the client's constant.
func startFakeWithFlagOff(t *testing.T) *multicatest.Server {
	t.Helper()
	return startFakeWithFlags(t, map[string]bool{"multica_v1": false})
}

// startFakeWithFlags starts a fake Multica API whose workspace reports flags.
func startFakeWithFlags(t *testing.T, flags map[string]bool) *multicatest.Server {
	t.Helper()
	server := startFakeMultica(t)
	server.AnswerJSON("GET /api/workspaces/"+fakeWorkspaceID, http.StatusOK, client.Workspace{FeatureFlags: flags})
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
	startFakeWithFlags(t, map[string]bool{client.FeatureMulticaV1: true})
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: `
resource "multica_project" "test" {
  title           = "never created"
  checkin_enabled = true
}
`}}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	failed.Match(t, regexp.MustCompile(`Check-in needs a Lead Agent`))
}
