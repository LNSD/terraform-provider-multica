package datasources_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccRuntimes_ProviderFilter_KeepsOnlyThatProvider(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	// `just test-acceptance-workspace` registers one runtime, of claude.
	config := `
data "multica_runtimes" "claude" {
  runtime_provider = "claude"
}

data "multica_runtimes" "codex" {
  runtime_provider = "codex"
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
		statecheck.ExpectKnownValue("data.multica_runtimes.claude", tfjsonpath.New("runtimes"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("data.multica_runtimes.claude", tfjsonpath.New("runtimes").AtSliceIndex(0).AtMapKey("id"), knownvalue.StringExact(runtimeID)),
		statecheck.ExpectKnownValue("data.multica_runtimes.codex", tfjsonpath.New("runtimes"), knownvalue.ListSizeExact(0)),
	)
}
