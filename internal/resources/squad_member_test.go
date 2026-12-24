package resources

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestSquadMemberResourceModel_AgainstSchema_HasAFieldPerAttribute(t *testing.T) {
	//* Given
	object := NewSquadMemberResource()

	//* When
	diags := readNullStateInto(t, object, &squadMemberResourceModel{})

	//* Then
	if diags.HasError() {
		t.Errorf("squadMemberResourceModel does not match the schema: %v", diags)
	}
}

func TestSquadMemberCreate_ReadBackFails_StateHoldsAddedMember(t *testing.T) {
	//* Given
	server := multicatest.Start(t)
	server.AnswerJSON("GET /api/squads/s1", http.StatusOK, client.Squad{ID: "s1", LeaderID: "a1"})
	// The members can be listed until one is added.
	added := false
	server.Handle("GET /api/squads/s1/members", func(w http.ResponseWriter, _ *http.Request) {
		if added {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("[]"))
	})
	server.Handle("POST /api/squads/s1/members", func(w http.ResponseWriter, _ *http.Request) {
		added = true
		w.WriteHeader(http.StatusCreated)
	})
	c := newClient(t, server.URL)
	planned := squadMemberResourceModel{
		SquadID:    types.StringValue("s1"),
		MemberType: types.StringValue("agent"),
		MemberID:   types.StringValue("a2"),
		Role:       types.StringUnknown(),
	}
	config := planned
	config.Role = types.StringNull()

	//* When
	resp := runCreate(t, &squadMemberResource{client: c}, &planned, &config)

	//* Then
	if errs := resp.Diagnostics.Errors(); len(errs) != 1 || errs[0].Summary() != "Unable to read squad members" {
		t.Errorf("errors = %v, want only the failed read-back", errs)
	}
	var state squadMemberResourceModel
	if diags := resp.State.Get(t.Context(), &state); diags.HasError() {
		t.Fatalf("reading the state: %v", diags)
	}
	want := planned
	want.Role = types.StringValue("")
	if state != want {
		t.Errorf("state = %v, want the added member %v", state, want)
	}
	var identity squadMemberIdentity
	if diags := resp.Identity.Get(t.Context(), &identity); diags.HasError() {
		t.Fatalf("reading the identity: %v", diags)
	}
	if identity != squadMemberIdentityOf(want) {
		t.Errorf("identity = %v, want %v", identity, squadMemberIdentityOf(want))
	}
}
