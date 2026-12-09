package multicatest_test

import (
	"context"
	"errors"
	"regexp"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// recordingT is a testing.TB that keeps the failures it is told about.
type recordingT struct {
	testing.TB
	failures int
}

func (r *recordingT) Errorf(string, ...any) { r.failures++ }
func (r *recordingT) Helper()               {}

func labelState() *tfjson.State {
	return &tfjson.State{Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{
		Resources: []*tfjson.StateResource{{
			Address:         "multica_label.test",
			Mode:            tfjson.ManagedResourceMode,
			Type:            "multica_label",
			AttributeValues: map[string]any{"id": "l1", "color": "#3b82f6"},
		}},
	}}}
}

func recordState(s *multicatest.State, state *tfjson.State) {
	var resp statecheck.CheckStateResponse
	s.Record().CheckState(context.Background(), statecheck.CheckStateRequest{State: state}, &resp)
}

func colorIs(color string) statecheck.StateCheck {
	return statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("color"), knownvalue.StringExact(color))
}

func TestStateCheck_WithMatchingCheck_Passes(t *testing.T) {
	//* Given
	created := multicatest.NewState("created")
	recordState(created, labelState())
	rt := &recordingT{TB: t}

	//* When
	created.Check(rt, colorIs("#3b82f6"))

	//* Then
	if rt.failures != 0 {
		t.Errorf("Check() failures = %d, want 0", rt.failures)
	}
}

func TestStateCheck_WithFailingChecks_ReportsEach(t *testing.T) {
	//* Given
	created := multicatest.NewState("created")
	recordState(created, labelState())
	rt := &recordingT{TB: t}

	//* When
	created.Check(rt, colorIs("#ef4444"), colorIs("#000000"), colorIs("#3b82f6"))

	//* Then
	if rt.failures != 2 {
		t.Errorf("Check() failures = %d, want 2", rt.failures)
	}
}

func TestStateCheck_WithNothingRecorded_Fails(t *testing.T) {
	//* Given
	created := multicatest.NewState("created")
	rt := &recordingT{TB: t}

	//* When
	created.Check(rt, colorIs("#3b82f6"))

	//* Then
	if rt.failures != 1 {
		t.Errorf("Check() failures = %d, want 1", rt.failures)
	}
}

func TestStateIDs_WithResourceOfType_ReturnsItsID(t *testing.T) {
	//* Given
	final := multicatest.NewState("final")
	recordState(final, labelState())
	rt := &recordingT{TB: t}

	//* When
	ids := final.IDs(rt, "multica_label")

	//* Then
	if len(ids) != 1 || ids[0] != "l1" || rt.failures != 0 {
		t.Errorf("IDs() = %v with %d failures, want [l1] and none", ids, rt.failures)
	}
}

func TestStateIDs_WithNoResourceOfType_Fails(t *testing.T) {
	//* Given
	final := multicatest.NewState("final")
	recordState(final, labelState())
	rt := &recordingT{TB: t}

	//* When
	ids := final.IDs(rt, "multica_agent")

	//* Then
	if len(ids) != 0 || rt.failures != 1 {
		t.Errorf("IDs() = %v with %d failures, want none and 1", ids, rt.failures)
	}
}

func TestPlanCheck_WithFailingCheck_Fails(t *testing.T) {
	//* Given
	updated := multicatest.NewPlan("updated")
	plan := &tfjson.Plan{ResourceChanges: []*tfjson.ResourceChange{{
		Address: "multica_label.test",
		Change:  &tfjson.Change{Actions: tfjson.Actions{tfjson.ActionUpdate}},
	}}}
	var resp plancheck.CheckPlanResponse
	updated.Record().CheckPlan(context.Background(), plancheck.CheckPlanRequest{Plan: plan}, &resp)
	rt := &recordingT{TB: t}

	//* When
	updated.Check(rt, plancheck.ExpectEmptyPlan(), plancheck.ExpectResourceAction("multica_label.test", plancheck.ResourceActionUpdate))

	//* Then
	if rt.failures != 1 {
		t.Errorf("Check() failures = %d, want 1", rt.failures)
	}
}

func TestPlanCheck_WithNothingRecorded_Fails(t *testing.T) {
	//* Given
	updated := multicatest.NewPlan("updated")
	rt := &recordingT{TB: t}

	//* When
	updated.Check(rt, plancheck.ExpectEmptyPlan())

	//* Then
	if rt.failures != 1 {
		t.Errorf("Check() failures = %d, want 1", rt.failures)
	}
}

func TestQueryCheck_WithFilteredCheck_ChecksOnlyMatchingResults(t *testing.T) {
	//* Given
	listed := multicatest.NewQuery("listed")
	found := []tfjson.ListResourceFoundData{
		{Address: "multica_label.test", Identity: map[string]any{"id": "l1"}},
		{Address: "multica_label.test", Identity: map[string]any{"id": "l2"}},
	}
	var resp querycheck.CheckQueryResponse
	listed.Record().CheckQuery(context.Background(), querycheck.CheckQueryRequest{Query: found}, &resp)
	rt := &recordingT{TB: t}

	//* When
	listed.Check(rt,
		querycheck.ExpectIdentity("multica_label.test", map[string]knownvalue.Check{"id": knownvalue.StringExact("l2")}),
		querycheck.ExpectNoIdentity("multica_label.test", map[string]knownvalue.Check{"id": knownvalue.StringExact("l3")}),
		querycheck.ExpectIdentity("multica_label.test", map[string]knownvalue.Check{"id": knownvalue.StringExact("l3")}),
	)

	//* Then
	if rt.failures != 1 {
		t.Errorf("Check() failures = %d, want 1", rt.failures)
	}
}

func TestQueryCheck_WithNothingRecorded_Fails(t *testing.T) {
	//* Given
	listed := multicatest.NewQuery("listed")
	rt := &recordingT{TB: t}

	//* When
	listed.Check(rt, querycheck.ExpectLength("multica_label.test", 0))

	//* Then
	if rt.failures != 1 {
		t.Errorf("Check() failures = %d, want 1", rt.failures)
	}
}

func TestErrorsMatch_WithOneErrorPerPattern_Passes(t *testing.T) {
	//* Given
	var failed multicatest.Errors
	_ = failed.Record(errors.New("Error: No member found"))
	rt := &recordingT{TB: t}

	//* When
	failed.Match(rt, regexp.MustCompile("No member found"))

	//* Then
	if rt.failures != 0 {
		t.Errorf("Match() failures = %d, want 0", rt.failures)
	}
}

func TestErrorsRecord_WithError_ReturnsNil(t *testing.T) {
	//* Given
	var failed multicatest.Errors
	stepErr := errors.New("boom")

	//* When
	err := failed.Record(stepErr)

	//* Then
	if err != nil {
		t.Errorf("Record() = %v, want nil", err)
	}
}

func TestErrorsMatch_WithNoErrorRecorded_Fails(t *testing.T) {
	//* Given
	var failed multicatest.Errors
	rt := &recordingT{TB: t}

	//* When
	failed.Match(rt, regexp.MustCompile("No member found"))

	//* Then
	if rt.failures != 1 {
		t.Errorf("Match() failures = %d, want 1", rt.failures)
	}
}

func TestErrorsMatch_WithErrorNotMatchingItsPattern_Fails(t *testing.T) {
	//* Given
	var failed multicatest.Errors
	_ = failed.Record(errors.New("second"))
	_ = failed.Record(errors.New("first"))
	rt := &recordingT{TB: t}

	//* When
	failed.Match(rt, regexp.MustCompile("first"), regexp.MustCompile("second"))

	//* Then
	if rt.failures != 2 {
		t.Errorf("Match() failures = %d, want 2", rt.failures)
	}
}
