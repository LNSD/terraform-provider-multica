package datasources_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccLabel_LookupByNameAndType_FindsTheLabel(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	// The same name on an issue label and an agent label: the resource type
	// picks one.
	config := fmt.Sprintf(`
resource "multica_label" "issue" {
  name  = %[1]q
  color = "#ef4444"
}

resource "multica_label" "agent" {
  resource_type = "agent"
  name          = %[1]q
  color         = "#3b82f6"
}

data "multica_label" "issue" {
  name       = %[1]q
  depends_on = [multica_label.issue, multica_label.agent]
}

data "multica_label" "agent" {
  name          = %[1]q
  resource_type = "agent"
  depends_on    = [multica_label.issue, multica_label.agent]
}
`, multicatest.Name("label"))

	applied := multicatest.NewState("applied")
	steps := []resource.TestStep{{Config: config, ConfigStateChecks: []statecheck.StateCheck{applied.Record()}}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: each resource's own test proves its destroy;
	// this test is about the lookup.
	applied.Check(t,
		sameID("data.multica_label.issue", "multica_label.issue"),
		statecheck.ExpectKnownValue("data.multica_label.issue", tfjsonpath.New("resource_type"), knownvalue.StringExact("issue")),
		sameID("data.multica_label.agent", "multica_label.agent"),
		statecheck.ExpectKnownValue("data.multica_label.agent", tfjsonpath.New("color"), knownvalue.StringExact("#3b82f6")),
	)
}

func TestAccLabel_EmptyResourceType_FailsPlan(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	// The server would read "" as issue, which state would not record.
	config := `
data "multica_label" "test" {
  name          = "bug"
  resource_type = ""
}
`

	var failed multicatest.Errors
	steps := []resource.TestStep{
		{Config: config},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ErrorCheck:               failed.Record,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: a data source creates nothing.
	failed.Match(t, regexp.MustCompile("resource_type value must be one of"))
}
