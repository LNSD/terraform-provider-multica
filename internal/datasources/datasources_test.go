package datasources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// statusKey looks up an issue status, a kind whose plural is not Kind+"s".
var statusKey = lookup{Attribute: "name", Kind: "issue status", Plural: "issue statuses", Value: "Done"}

func isDone(name string) bool { return name == "Done" }

func TestFindOne_WithNoMatch_ReportsNotFound(t *testing.T) {
	//* Given
	items := []string{"Todo", "Blocked"}
	var diagnostics diag.Diagnostics

	//* When
	_, ok := findOne(items, isDone, statusKey, &diagnostics)

	//* Then
	if ok {
		t.Fatalf("ok = true, want false")
	}
	if got, want := diagnostics.Errors()[0].Summary(), "No issue status found"; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}

func TestFindOne_WithOneMatch_ReturnsIt(t *testing.T) {
	//* Given
	items := []string{"Todo", "Done"}
	var diagnostics diag.Diagnostics

	//* When
	got, ok := findOne(items, isDone, statusKey, &diagnostics)

	//* Then
	if !ok || got != "Done" || diagnostics.HasError() {
		t.Errorf("findOne = %q, %v, errors %v; want \"Done\", true, none", got, ok, diagnostics.Errors())
	}
}

func TestFindOne_WithSeveralMatches_ReportsSeveralWithPlural(t *testing.T) {
	//* Given
	items := []string{"Done", "Todo", "Done"}
	var diagnostics diag.Diagnostics

	//* When
	_, ok := findOne(items, isDone, statusKey, &diagnostics)

	//* Then
	if ok {
		t.Fatalf("ok = true, want false")
	}
	if got, want := diagnostics.Errors()[0].Summary(), "Several issue statuses found"; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
	if got, want := diagnostics.Errors()[0].Detail(), `2 issue statuses have name "Done" in the configured workspace. Rename one of them in Multica so the lookup names exactly one.`; got != want {
		t.Errorf("detail = %q, want %q", got, want)
	}
}
