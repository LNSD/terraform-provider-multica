package datasources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

type namedItem struct {
	Name string
}

// findOneLookup uses a kind whose plural is irregular, so the diagnostic
// must name "issue statuses", not "issue statuss".
var findOneLookup = lookup{
	Attribute: "name",
	Kind:      "issue status",
	Plural:    "issue statuses",
	Value:     "Done",
}

func matchName(name string) func(namedItem) bool {
	return func(item namedItem) bool { return item.Name == name }
}

func TestFindOneReturnsTheOnlyMatch(t *testing.T) {
	items := []namedItem{{Name: "Todo"}, {Name: "Done"}}
	var diagnostics diag.Diagnostics

	got, ok := findOne(items, matchName("Done"), findOneLookup, &diagnostics)

	if !ok || got.Name != "Done" {
		t.Fatalf("findOne() = %+v, %t; want Done, true", got, ok)
	}
	if diagnostics.HasError() {
		t.Fatalf("findOne() reported %v; want no error", diagnostics)
	}
}

func TestFindOneReportsNoMatch(t *testing.T) {
	items := []namedItem{{Name: "Todo"}}
	var diagnostics diag.Diagnostics

	_, ok := findOne(items, matchName("Done"), findOneLookup, &diagnostics)

	if ok {
		t.Fatal("findOne() found an item; want none")
	}
	assertSummary(t, diagnostics, "No issue status found")
}

func TestFindOneReportsSeveralMatchesWithTheIrregularPlural(t *testing.T) {
	items := []namedItem{{Name: "Done"}, {Name: "Done"}}
	var diagnostics diag.Diagnostics

	_, ok := findOne(items, matchName("Done"), findOneLookup, &diagnostics)

	if ok {
		t.Fatal("findOne() picked one of several matches; want none")
	}
	assertSummary(t, diagnostics, "Several issue statuses found")
}

// assertSummary checks that diagnostics holds exactly one error with the
// given summary.
func assertSummary(t *testing.T, diagnostics diag.Diagnostics, summary string) {
	t.Helper()
	if len(diagnostics) != 1 {
		t.Fatalf("got %d diagnostics; want 1", len(diagnostics))
	}
	if got := diagnostics[0].Summary(); got != summary {
		t.Fatalf("summary = %q; want %q", got, summary)
	}
}
