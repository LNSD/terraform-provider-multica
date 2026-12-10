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

// The deprecated names, multica_member and multica_members, are read
// beside the current ones in each test: they must keep working until removed.

func TestAccMember_LookupByEmail_FindsTheOwner(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
	// Upper case, to show the lookup ignores case.
	config := fmt.Sprintf(`
data "multica_workspace_member" "test" {
  email = %[1]q
}

data "multica_member" "test" {
  email = %[1]q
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
	var checks []statecheck.StateCheck
	for _, address := range []string{"data.multica_workspace_member.test", "data.multica_member.test"} {
		checks = append(checks,
			statecheck.ExpectKnownValue(address, tfjsonpath.New("id"), knownvalue.NotNull()),
			statecheck.ExpectKnownValue(address, tfjsonpath.New("user_id"), knownvalue.NotNull()),
			statecheck.ExpectKnownValue(address, tfjsonpath.New("email"), knownvalue.StringExact(email)),
			statecheck.ExpectKnownValue(address, tfjsonpath.New("role"), knownvalue.StringExact("owner")),
		)
	}
	applied.Check(t, checks...)
}

func TestAccMember_UnknownEmail_Fails(t *testing.T) {
	//* Given
	configs := []string{`
data "multica_workspace_member" "test" {
  email = "nobody@example.com"
}
`, `
data "multica_member" "test" {
  email = "nobody@example.com"
}
`}

	failures := make([]multicatest.Errors, len(configs))

	//* When
	for i, config := range configs {
		resource.Test(t, resource.TestCase{
			ErrorCheck:               failures[i].Record,
			ProtoV6ProviderFactories: providerFactories(),
			Steps:                    []resource.TestStep{{Config: config}},
		})
	}

	//* Then
	// No destroy assertion: a data source creates nothing.
	for i := range failures {
		failures[i].Match(t, regexp.MustCompile("No member found"))
	}
}

func TestAccMembers_NoFilter_ListsTheOwner(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
	config := `
data "multica_workspace_members" "test" {}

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
	var checks []statecheck.StateCheck
	for _, address := range []string{"data.multica_workspace_members.test", "data.multica_members.test"} {
		checks = append(checks,
			statecheck.ExpectKnownValue(address, tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
			statecheck.ExpectKnownValue(address, tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
		)
	}
	applied.Check(t, checks...)
}

func TestAccMembers_RoleFilter_KeepsOnlyThatRole(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
	config := `
data "multica_workspace_members" "owners" {
  role = "owner"
}

data "multica_workspace_members" "admins" {
  role = "admin"
}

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
	var checks []statecheck.StateCheck
	for _, prefix := range []string{"data.multica_workspace_members", "data.multica_members"} {
		checks = append(checks,
			statecheck.ExpectKnownValue(prefix+".owners", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
			statecheck.ExpectKnownValue(prefix+".owners", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
			statecheck.ExpectKnownValue(prefix+".admins", tfjsonpath.New("members"), knownvalue.ListSizeExact(0)),
		)
	}
	applied.Check(t, checks...)
}
