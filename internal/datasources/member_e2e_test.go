package datasources_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/provider"
)

// envMemberEmail names the email of the user who owns the acceptance
// workspace, its only member.
const envMemberEmail = "MULTICA_TEST_MEMBER_EMAIL"

// providerFactories serves the provider in-process to the test framework,
// with a new provider instance for every server it starts.
func providerFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"multica": func() (tfprotov6.ProviderServer, error) {
			return providerserver.NewProtocol6WithError(provider.New("test")())()
		},
	}
}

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

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: a data source creates nothing.
		ProtoV6ProviderFactories: providerFactories(),
		Steps: []resource.TestStep{{
			Config: config,
			//* Then
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("user_id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("email"), knownvalue.StringExact(email)),
				statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("role"), knownvalue.StringExact("owner")),
			},
		}},
	})
}

func TestAccMember_UnknownEmail_Fails(t *testing.T) {
	//* Given
	config := `
data "multica_member" "test" {
  email = "nobody@example.com"
}
`

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: a data source creates nothing.
		ProtoV6ProviderFactories: providerFactories(),
		Steps: []resource.TestStep{{
			Config: config,
			//* Then
			ExpectError: regexp.MustCompile("Member not found"),
		}},
	})
}

func TestAccMembers_NoFilter_ListsTheOwner(t *testing.T) {
	//* Given
	email := requireMemberEmail(t)
	config := `
data "multica_members" "test" {}
`

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: a data source creates nothing.
		ProtoV6ProviderFactories: providerFactories(),
		Steps: []resource.TestStep{{
			Config: config,
			//* Then
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.multica_members.test", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
				statecheck.ExpectKnownValue("data.multica_members.test", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
			},
		}},
	})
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

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: a data source creates nothing.
		ProtoV6ProviderFactories: providerFactories(),
		Steps: []resource.TestStep{{
			Config: config,
			//* Then
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.multica_members.owners", tfjsonpath.New("members"), knownvalue.ListSizeExact(1)),
				statecheck.ExpectKnownValue("data.multica_members.owners", tfjsonpath.New("members").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(email)),
				statecheck.ExpectKnownValue("data.multica_members.admins", tfjsonpath.New("members"), knownvalue.ListSizeExact(0)),
			},
		}},
	})
}
