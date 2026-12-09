package datasources_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// envMemberEmail names the email of the user who owns the acceptance
// workspace, its only member.
const envMemberEmail = "MULTICA_TEST_MEMBER_EMAIL"

// requireMemberEmail returns the owner's email, failing an acceptance run
// that lacks it. Without TF_ACC, resource.Test skips the test.
func requireMemberEmail(t *testing.T) string {
	t.Helper()
	email := os.Getenv(envMemberEmail)
	if email == "" && os.Getenv("TF_ACC") != "" {
		t.Fatalf("%s must be set for acceptance tests", envMemberEmail)
	}
	return email
}

func TestAccMember_LookupByEmail_FindsTheOwner(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
	// Upper case, to show the lookup ignores case.
	config := fmt.Sprintf(`
data "multica_member" "test" {
  email = %q
}
`, strings.ToUpper(email))

	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories(),
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: each resource's own test proves its destroy;
	// this test is about the lookup.
	applied.Check(t,
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("user_id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("email"), knownvalue.StringExact(email)),
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("role"), knownvalue.StringExact("owner")),
	)
}

func TestAccMember_UnknownEmail_Fails(t *testing.T) {
	//* Given
	config := `
data "multica_member" "test" {
  email = "nobody@example.com"
}
`

	var failed multicatest.Errors
	steps := []resource.TestStep{
		{Config: config},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ErrorCheck:               failed.Record,
		ProtoV6ProviderFactories: providerFactories(),
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: a data source creates nothing.
	failed.Match(t, regexp.MustCompile("No member found"))
}

func TestAccMembers_NoFilter_ListsTheOwner(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
	config := `
data "multica_members" "test" {}
`

	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories(),
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: each resource's own test proves its destroy;
	// this test is about the lookup.
	applied.Check(t,
		statecheck.ExpectKnownValue("data.multica_members.test", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("data.multica_members.test", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
	)
}

func TestAccMembers_RoleFilter_KeepsOnlyThatRole(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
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
		ProtoV6ProviderFactories: providerFactories(),
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: each resource's own test proves its destroy;
	// this test is about the lookup.
	applied.Check(t,
		statecheck.ExpectKnownValue("data.multica_members.owners", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("data.multica_members.owners", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
		statecheck.ExpectKnownValue("data.multica_members.admins", tfjsonpath.New("members"), knownvalue.ListSizeExact(0)),
	)
}
