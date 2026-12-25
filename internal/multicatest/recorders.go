package multicatest

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/querycheck/queryfilter"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
)

// The recorders let a framework-driven test keep its assertions under
// //* Then (docs/code/tests-functions.md §2). A step built under //* Given
// holds a recorder, resource.Test fills it, and the test asserts on what it
// recorded after the call. Each recorder is named for its step, since a
// failure reported under Then carries no "Step N/M" prefix.

// State records the state after the step it is in, for the checks a test
// runs under //* Then.
type State struct {
	step  string
	state *tfjson.State
}

// NewState returns a State recorder for the step named step.
func NewState(step string) *State {
	return &State{step: step}
}

// Record is the statecheck.StateCheck that records the step's state. It
// never fails.
func (s *State) Record() statecheck.StateCheck {
	return stateRecorder{s}
}

// Check runs checks against the recorded state, the way the framework runs
// a step's ConfigStateChecks, and reports each one that fails.
func (s *State) Check(tb testing.TB, checks ...statecheck.StateCheck) {
	tb.Helper()
	if s.state == nil {
		tb.Errorf("%s: no state recorded", s.step)
		return
	}
	for _, check := range checks {
		var resp statecheck.CheckStateResponse
		check.CheckState(tb.Context(), statecheck.CheckStateRequest{State: s.state}, &resp)
		if resp.Error != nil {
			tb.Errorf("%s: %v", s.step, resp.Error)
		}
	}
}

// IDs returns the id of every root module resource of resourceType in the
// recorded state. It fails t when there is none, so a misspelt type cannot
// pass unchecked.
func (s *State) IDs(tb testing.TB, resourceType string) []string {
	tb.Helper()
	var ids []string
	if s.state != nil && s.state.Values != nil && s.state.Values.RootModule != nil {
		for _, r := range s.state.Values.RootModule.Resources {
			if r.Type != resourceType || r.Mode != tfjson.ManagedResourceMode {
				continue
			}
			id, _ := r.AttributeValues["id"].(string)
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		tb.Errorf("%s: no %s in the recorded state", s.step, resourceType)
	}
	return ids
}

// Attribute returns the string attribute name of the resource at address in
// the recorded state, for a later step to use. It stops the test when there
// is none.
func (s *State) Attribute(tb testing.TB, address, name string) string {
	tb.Helper()
	value, err := StateAttribute(s.state, address, name)
	if err != nil {
		tb.Fatalf("%s: %v", s.step, err)
	}
	return value
}

type stateRecorder struct{ into *State }

func (r stateRecorder) CheckState(_ context.Context, req statecheck.CheckStateRequest, _ *statecheck.CheckStateResponse) {
	r.into.state = req.State
}

// Plan records a plan of the step it is in, from whichever ConfigPlanChecks
// phase holds it, for the checks a test runs under //* Then.
type Plan struct {
	step string
	plan *tfjson.Plan
}

// NewPlan returns a Plan recorder for the step named step.
func NewPlan(step string) *Plan {
	return &Plan{step: step}
}

// Record is the plancheck.PlanCheck that records the plan. It never fails.
func (p *Plan) Record() plancheck.PlanCheck {
	return planRecorder{p}
}

// Check runs checks against the recorded plan and reports each one that
// fails.
func (p *Plan) Check(tb testing.TB, checks ...plancheck.PlanCheck) {
	tb.Helper()
	if p.plan == nil {
		tb.Errorf("%s: no plan recorded", p.step)
		return
	}
	for _, check := range checks {
		var resp plancheck.CheckPlanResponse
		check.CheckPlan(tb.Context(), plancheck.CheckPlanRequest{Plan: p.plan}, &resp)
		if resp.Error != nil {
			tb.Errorf("%s: %v", p.step, resp.Error)
		}
	}
}

type planRecorder struct{ into *Plan }

func (r planRecorder) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, _ *plancheck.CheckPlanResponse) {
	r.into.plan = req.Plan
}

// Query records the results of the query step it is in, for the checks a
// test runs under //* Then.
type Query struct {
	step     string
	recorded bool
	request  querycheck.CheckQueryRequest
}

// NewQuery returns a Query recorder for the step named step.
func NewQuery(step string) *Query {
	return &Query{step: step}
}

// Record is the querycheck.QueryResultCheck that records the query's
// results. It never fails.
func (q *Query) Record() querycheck.QueryResultCheck {
	return queryRecorder{q}
}

// Check runs checks against the recorded results, applying each check's
// filters first as the framework does, and reports each one that fails.
func (q *Query) Check(tb testing.TB, checks ...querycheck.QueryResultCheck) {
	tb.Helper()
	if !q.recorded {
		tb.Errorf("%s: no query results recorded", q.step)
		return
	}
	for _, check := range checks {
		req := q.request
		if filtered, ok := check.(querycheck.QueryResultCheckWithFilters); ok {
			found, err := filter(tb.Context(), filtered, req.Query)
			if err != nil {
				tb.Errorf("%s: %v", q.step, err)
				continue
			}
			req.Query = found
		}
		var resp querycheck.CheckQueryResponse
		check.CheckQuery(tb.Context(), req, &resp)
		if resp.Error != nil {
			tb.Errorf("%s: %v", q.step, resp.Error)
		}
	}
}

// filter keeps the results any of check's filters includes, or all of them
// when it has none, as the framework's query runner does.
func filter(ctx context.Context, check querycheck.QueryResultCheckWithFilters, results []tfjson.ListResourceFoundData) ([]tfjson.ListResourceFoundData, error) {
	filters := check.QueryFilters(ctx)
	if len(filters) == 0 {
		return results, nil
	}
	kept := []tfjson.ListResourceFoundData{}
	for _, result := range results {
		keep := false
		for _, f := range filters {
			var resp queryfilter.FilterQueryResponse
			f.Filter(ctx, queryfilter.FilterQueryRequest{QueryItem: result}, &resp)
			if resp.Error != nil {
				return nil, resp.Error
			}
			keep = keep || resp.Include
		}
		if keep {
			kept = append(kept, result)
		}
	}
	return kept, nil
}

type queryRecorder struct{ into *Query }

func (r queryRecorder) CheckQuery(_ context.Context, req querycheck.CheckQueryRequest, _ *querycheck.CheckQueryResponse) {
	r.into.request = req
	r.into.recorded = true
}

// Errors records the errors of the steps that fail, as a TestCase's
// ErrorCheck, for the test to match under //* Then.
type Errors struct {
	errs []error
}

// Record is the TestCase ErrorCheck. It keeps err and returns nil, so the
// framework goes on to the next step as it does after a matched
// ExpectError.
func (e *Errors) Record(err error) error {
	e.errs = append(e.errs, err)
	return nil
}

// Match fails t unless exactly one error per pattern was recorded, each
// matching its pattern, in step order.
func (e *Errors) Match(tb testing.TB, patterns ...*regexp.Regexp) {
	tb.Helper()
	if len(e.errs) != len(patterns) {
		tb.Errorf("recorded %d step errors, want %d: %v", len(e.errs), len(patterns), e.errs)
		return
	}
	for i, pattern := range patterns {
		if !pattern.MatchString(e.errs[i].Error()) {
			tb.Errorf("step error %d = %q, want a match for %q", i+1, e.errs[i], pattern)
		}
	}
}

// Snapshot records, at the step it is in, an object a test reads from the
// server, such as a value the state does not hold, for the test to assert
// under //* Then.
type Snapshot[T any] struct {
	step     string
	object   T
	err      error
	recorded bool
}

// NewSnapshot returns a Snapshot recorder for the step named step.
func NewSnapshot[T any](step string) *Snapshot[T] {
	return &Snapshot[T]{step: step}
}

// Step is the name of the step the snapshot records.
func (s *Snapshot[T]) Step() string { return s.step }

// Record is the statecheck.StateCheck that calls read with the step's
// state and keeps what it returns. It never fails the step: a read error is
// reported by Object.
func (s *Snapshot[T]) Record(read func(ctx context.Context, state *tfjson.State) (T, error)) statecheck.StateCheck {
	return snapshotRecorder[T]{into: s, read: read}
}

// Object returns the recorded object, failing tb when none was read.
func (s *Snapshot[T]) Object(tb testing.TB) (T, bool) {
	tb.Helper()
	switch {
	case !s.recorded:
		tb.Errorf("%s: no object recorded", s.step)
	case s.err != nil:
		tb.Errorf("%s: %v", s.step, s.err)
	}
	return s.object, s.recorded && s.err == nil
}

type snapshotRecorder[T any] struct {
	into *Snapshot[T]
	read func(ctx context.Context, state *tfjson.State) (T, error)
}

func (r snapshotRecorder[T]) CheckState(ctx context.Context, req statecheck.CheckStateRequest, _ *statecheck.CheckStateResponse) {
	r.into.recorded = true
	r.into.object, r.into.err = r.read(ctx, req.State)
}

// StateAttribute returns the string attribute name of the resource at
// address in state, or an error when state has no such resource or
// attribute.
func StateAttribute(state *tfjson.State, address, name string) (string, error) {
	if state != nil && state.Values != nil && state.Values.RootModule != nil {
		for _, r := range state.Values.RootModule.Resources {
			if r.Address == address {
				value, ok := r.AttributeValues[name].(string)
				if !ok {
					return "", fmt.Errorf("%s has no string attribute %s in state", address, name)
				}
				return value, nil
			}
		}
	}
	return "", fmt.Errorf("%s is not in state", address)
}

// StateID returns the ID of the resource at address in state.
func StateID(state *tfjson.State, address string) (string, error) {
	return StateAttribute(state, address, "id")
}
