package datasources_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// multica_members is the deprecated name of multica_workspace_members: it must
// keep working until removed.

func TestAccMembers_NoFilter_ListsTheOwner(t *testing.T) {
	//* Given
	email := multicatest.RequireMemberEmail(t)
	config := `data "multica_members" "test" {}`

	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: a data source creates nothing.
	applied.Check(t,
		statecheck.ExpectKnownValue("data.multica_members.test", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("data.multica_members.test", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
	)
}

func TestAccMembers_RoleFilter_KeepsOnlyThatRole(t *testing.T) {
	//* Given
	email := multicatest.RequireMemberEmail(t)
	config := `
data "multica_members" "owners" {
  role = "owner"
}

data "multica_members" "admins" {
  role = "admin"
}
`

	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: a data source creates nothing.
	applied.Check(t,
		statecheck.ExpectKnownValue("data.multica_members.owners", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("data.multica_members.owners", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
		statecheck.ExpectKnownValue("data.multica_members.admins", tfjsonpath.New("members"), knownvalue.ListSizeExact(0)),
	)
}
