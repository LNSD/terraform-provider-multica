package datasources_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccSystemWakeup_LookupByRule_ReadsTheDefault(t *testing.T) {
	//* Given
	config := `
data "multica_system_wakeup" "test" {
  rule = "child_done"
}
`

	//* When
	applyAndCheck(t, config,
		//* Then
		statecheck.ExpectKnownValue("data.multica_system_wakeup.test", tfjsonpath.New("rule"), knownvalue.StringExact("child_done")),
		statecheck.ExpectKnownValue("data.multica_system_wakeup.test", tfjsonpath.New("builtin_instruction"), knownvalue.NotNull()),
	)
}
