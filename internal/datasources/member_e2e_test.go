package datasources_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// multica_member is the deprecated name of multica_workspace_member: it must
// keep working until removed.

func TestAccMember_LookupByEmail_FindsTheOwner(t *testing.T) {
	//* Given
	email := multicatest.RequireMemberEmail(t)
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
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: a data source creates nothing.
	applied.Check(t,
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("user_id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("email"), knownvalue.StringExact(email)),
		statecheck.ExpectKnownValue("data.multica_member.test", tfjsonpath.New("role"), knownvalue.StringExact("owner")),
	)
}

func TestAccMember_UnknownEmail_FailsPlan(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := `
data "multica_member" "test" {
  email = "nobody@example.com"
}
`

	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: config}}

	//* When
	resource.Test(t, resource.TestCase{
		ErrorCheck:               failed.Record,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: a data source creates nothing.
	failed.Match(t, regexp.MustCompile("No member found"))
}
