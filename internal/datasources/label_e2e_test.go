package datasources_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccLabel_LookupByNameAndType_FindsTheLabel(t *testing.T) {
	//* Given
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
`, testName("label"))

	checks := []statecheck.StateCheck{
		sameID("data.multica_label.issue", "multica_label.issue"),
		statecheck.ExpectKnownValue("data.multica_label.issue", tfjsonpath.New("resource_type"), knownvalue.StringExact("issue")),
		sameID("data.multica_label.agent", "multica_label.agent"),
		statecheck.ExpectKnownValue("data.multica_label.agent", tfjsonpath.New("color"), knownvalue.StringExact("#3b82f6")),
	}

	//* When
	applyAndCheck(t, config, checks)

	//* Then
	// applyAndCheck has failed t unless every check held.
}

func TestAccLabel_EmptyResourceType_Fails(t *testing.T) {
	//* Given
	// The server would read "" as issue, which state would not record.
	config := `
data "multica_label" "test" {
  name          = "bug"
  resource_type = ""
}
`

	steps := []resource.TestStep{
		{Config: config, ExpectError: regexp.MustCompile("resource_type value must be one of")},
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
