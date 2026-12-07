package datasources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// envRuntimeID names the runtime the acceptance tests create agents on.
const envRuntimeID = "MULTICA_TEST_RUNTIME_ID"

// requireRuntimeID returns the test runtime, failing an acceptance run that
// lacks it. Without TF_ACC, resource.Test skips the test.
func requireRuntimeID(t *testing.T) string {
	t.Helper()
	runtimeID := os.Getenv(envRuntimeID)
	if runtimeID == "" && os.Getenv("TF_ACC") != "" {
		t.Fatalf("%s must be set for acceptance tests", envRuntimeID)
	}
	return runtimeID
}

// testName returns a name unique to this test process, so runs against a
// shared server do not see each other's objects.
func testName(object string) string {
	return fmt.Sprintf("tf-acc-ds-%s-%d", object, os.Getpid())
}

// applyAndCheck applies config, which creates objects with resources and
// looks them up with data sources, and runs checks on the result.
func applyAndCheck(t *testing.T, config string, checks ...statecheck.StateCheck) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: each resource's own test proves its destroy; these
		// tests are about the lookup.
		ProtoV6ProviderFactories: providerFactories(),
		Steps:                    []resource.TestStep{{Config: config, ConfigStateChecks: checks}},
	})
}

// sameID checks that the data source found the object the resource created.
func sameID(dataSource, resource string) statecheck.StateCheck {
	return statecheck.CompareValuePairs(dataSource, tfjsonpath.New("id"), resource, tfjsonpath.New("id"), compare.ValuesSame())
}
