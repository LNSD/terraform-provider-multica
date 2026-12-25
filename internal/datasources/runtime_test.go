package datasources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestRuntimeModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewRuntimeDataSource()

	//* When
	diags := readNullStateInto(t, object, &runtimeModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("runtimeModel does not match the schema: %v", diags)
	}
}

func TestRuntimeModel_WithNoOwnerID_ReadsNull(t *testing.T) {
	//* Given
	input := client.Runtime{}

	//* When
	got := newRuntimeModel(input)

	//* Then
	assertNull(t, "owner_id", got.OwnerID)
}

func TestRuntimeRead_WithNoMatchForItsProvider_ReportsNotFound(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/runtimes", http.StatusOK, []client.Runtime{{ID: "r1", Name: "laptop", Provider: "claude"}})
	object := &runtimeDataSource{}
	req := configureLookup(t, object, server, map[string]string{"name": "laptop", "runtime_provider": "codex"})
	var resp datasource.ReadResponse

	//* When
	object.Read(t.Context(), req, &resp)

	//* Then
	assertLookupError(t, resp.Diagnostics,
		"No runtime found",
		`No runtime with name "laptop" and runtime_provider "codex" is in the configured workspace. Check the exact value in Multica. Private runtimes are only visible to their owner and the members they are shared with.`,
	)
}

func TestRuntimeRead_WithSeveralMatches_ReportsThem(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/runtimes", http.StatusOK, []client.Runtime{{ID: "r1", Name: "laptop", Provider: "claude"}, {ID: "r2", Name: "laptop", Provider: "codex"}})
	object := &runtimeDataSource{}
	req := configureLookup(t, object, server, map[string]string{"name": "laptop"})
	var resp datasource.ReadResponse

	//* When
	object.Read(t.Context(), req, &resp)

	//* Then
	assertLookupError(t, resp.Diagnostics,
		"Several runtimes found",
		`2 runtimes have name "laptop" in the configured workspace. Set runtime_provider, or rename one of them in Multica, so the lookup names exactly one.`,
	)
}

func TestRuntimeRead_WithSeveralMatchesForItsProvider_ReportsThem(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/runtimes", http.StatusOK, []client.Runtime{{ID: "r1", Name: "laptop", Provider: "codex"}, {ID: "r2", Name: "laptop", Provider: "codex"}})
	object := &runtimeDataSource{}
	req := configureLookup(t, object, server, map[string]string{"name": "laptop", "runtime_provider": "codex"})
	var resp datasource.ReadResponse

	//* When
	object.Read(t.Context(), req, &resp)

	//* Then
	assertLookupError(t, resp.Diagnostics,
		"Several runtimes found",
		`2 runtimes have name "laptop" and runtime_provider "codex" in the configured workspace. Rename one of them in Multica so the lookup names exactly one.`,
	)
}
