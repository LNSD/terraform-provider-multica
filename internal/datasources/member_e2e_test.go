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

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("user_id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("email"), knownvalue.StringExact(email)),
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("role"), knownvalue.StringExact("owner")),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}

func TestAccMember_UnknownEmail_Fails(t *testing.T) {
	//* Given
	config := `
data "multica_member" "test" {
  email = "nobody@example.com"
}
`

	steps := []resource.TestStep{
		{Config: config, ExpectError: regexp.MustCompile("No member found")},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: a data source creates nothing.
		ProtoV6ProviderFactories: providerFactories(),
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the plan failed with that error.
}

func TestAccMembers_NoFilter_ListsTheOwner(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
	config := `
data "multica_members" "test" {}
`

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue("data.multica_members.test", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("data.multica_members.test", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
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

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue("data.multica_members.owners", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("data.multica_members.owners", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
		statecheck.ExpectKnownValue("data.multica_members.admins", tfjsonpath.New("members"), knownvalue.ListSizeExact(0)),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}
