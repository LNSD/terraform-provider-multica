package datasources_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/provider"
)

// providerFactories serves the provider in-process to the test framework,
// with a new provider instance for every server it starts.
func providerFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"multica": func() (tfprotov6.ProviderServer, error) {
			return providerserver.NewProtocol6WithError(provider.New("test")())()
		},
	}
}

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

// testName returns a name unique to this test process, so runs against a
// shared server do not see each other's objects.
func testName(object string) string {
	return fmt.Sprintf("tf-acc-ds-%s-%d", object, os.Getpid())
}

// sameID checks that the data source found the object the resource created.
func sameID(dataSource, resource string) statecheck.StateCheck {
	return statecheck.CompareValuePairs(dataSource, tfjsonpath.New("id"), resource, tfjsonpath.New("id"), compare.ValuesSame())
}
