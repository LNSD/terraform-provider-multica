package datasources_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func TestAccRuntime_LookupByName_FindsTheRuntime(t *testing.T) {
	//* Given
	runtimeID := multicatest.RequireRuntimeID(t)
	// The runtime `just test-acceptance-workspace` registers.
	config := `
data "multica_runtime" "test" {
  name = "acceptance"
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
		statecheck.ExpectKnownValue("data.multica_runtime.test", tfjsonpath.New("id"), knownvalue.StringExact(runtimeID)),
		statecheck.ExpectKnownValue("data.multica_runtime.test", tfjsonpath.New("runtime_provider"), knownvalue.StringExact("claude")),
		statecheck.ExpectKnownValue("data.multica_runtime.test", tfjsonpath.New("daemon_id"), knownvalue.StringExact("acceptance")),
	)
}
