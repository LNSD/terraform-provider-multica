package resources_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// The variables that name the server, token and workspace the acceptance
// tests run against, and the runtime they create agents on.
const (
	envServerURL = "MULTICA_SERVER_URL"
	envToken     = "MULTICA_TOKEN"
	envWorkspace = "MULTICA_WORKSPACE"
	envRuntimeID = "MULTICA_TEST_RUNTIME_ID"
)

// acceptanceRun reports whether this is an acceptance run, one with TF_ACC set.
func acceptanceRun() bool {
	return os.Getenv("TF_ACC") != ""
}

// testName returns a name unique to this test process, so runs against a
// shared server do not see each other's objects.
func testName(object string) string {
	return fmt.Sprintf("tf-acc-%s-%d", object, os.Getpid())
}

// requireAcceptanceEnv skips the test unless the variables it needs are set.
// TF_ACC itself is checked by resource.Test.
func requireAcceptanceEnv(t *testing.T) string {
	t.Helper()
	requireServerEnv(t)
	if os.Getenv(envRuntimeID) == "" && acceptanceRun() {
		t.Fatalf("%s must be set for acceptance tests", envRuntimeID)
	}
	return os.Getenv(envRuntimeID)
}

// requireServerEnv is requireAcceptanceEnv for a test that needs no runtime.
func requireServerEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{envServerURL, envToken, envWorkspace} {
		if os.Getenv(name) == "" && acceptanceRun() {
			t.Fatalf("%s must be set for acceptance tests", name)
		}
	}
}

// acceptanceClient is a client for the server and workspace the acceptance
// tests run against.
func acceptanceClient() (*client.Client, error) {
	return client.New(client.Config{
		ServerURL:   os.Getenv(envServerURL),
		Token:       os.Getenv(envToken),
		WorkspaceID: client.WorkspaceID(os.Getenv(envWorkspace)),
	})
}

// requireAcceptanceClient is acceptanceClient for a test body: it fails the
// test when the client cannot be built.
func requireAcceptanceClient(t *testing.T) *client.Client {
	t.Helper()
	multicaClient, err := acceptanceClient()
	if err != nil {
		t.Fatalf("acceptanceClient() error = %v", err)
	}
	return multicaClient
}

// importID returns an ImportStateIdFunc that joins, with "/", the given
// attributes of the resource at address, as a composite import ID.
func importID(address string, attributes ...string) resource.ImportStateIdFunc {
	return func(state *terraform.State) (string, error) {
		found, ok := state.RootModule().Resources[address]
		if !ok {
			return "", fmt.Errorf("%s is not in state", address)
		}
		values := []string{}
		for _, attribute := range attributes {
			values = append(values, found.Primary.Attributes[attribute])
		}
		return strings.Join(values, "/"), nil
	}
}

// checkDestroyed is a CheckDestroy that fails while get still finds a
// resource of resourceType from the final state. It fails too when the state
// holds no such resource, so a misspelt type cannot pass unchecked.
func checkDestroyed(t *testing.T, resourceType string, get func(context.Context, *client.Client, string) error) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		multicaClient, err := acceptanceClient()
		if err != nil {
			return err
		}
		checked := 0
		for _, rs := range s.RootModule().Resources {
			if rs.Type != resourceType {
				continue
			}
			checked++
			if err := get(t.Context(), multicaClient, rs.Primary.ID); !client.IsNotFound(err) {
				return fmt.Errorf("%s %s after destroy: err = %v, want 404", resourceType, rs.Primary.ID, err) //nolint:errorlint // err may be nil, and the message only reports it
			}
		}
		if checked == 0 {
			return fmt.Errorf("no %s in the final state to check", resourceType)
		}
		return nil
	}
}

// checkLeftInPlace is a CheckDestroy for a resource whose destroy only
// forgets the object: it fails unless get still finds every resource of
// resourceType from the final state. It fails too when the state holds no
// such resource, so a misspelt type cannot pass unchecked.
func checkLeftInPlace(t *testing.T, resourceType string, get func(context.Context, *client.Client, string) error) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		multicaClient, err := acceptanceClient()
		if err != nil {
			return err
		}
		checked := 0
		for _, rs := range s.RootModule().Resources {
			if rs.Type != resourceType {
				continue
			}
			checked++
			if err := get(t.Context(), multicaClient, rs.Primary.ID); err != nil {
				return fmt.Errorf("%s %s after destroy: %w, want it left in place", resourceType, rs.Primary.ID, err)
			}
		}
		if checked == 0 {
			return fmt.Errorf("no %s in the final state to check", resourceType)
		}
		return nil
	}
}

// captureString is a knownvalue.Check that stores the string it checks, for
// a later step to use.
type captureString struct{ into *string }

// CheckValue stores value and fails only when it is not a string.
func (c captureString) CheckValue(value any) error {
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("value = %T, want string", value)
	}
	*c.into = text
	return nil
}

// String names the check in failure messages.
func (c captureString) String() string { return "any string" }

// expectNotInState is a statecheck.StateCheck that fails when any attribute
// of the resource at address holds secret, so a write-only value has not
// leaked into state.
type expectNotInState struct {
	address string
	secret  string
}

// CheckState looks for secret in every attribute value of the resource.
func (e expectNotInState) CheckState(_ context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	for _, r := range req.State.Values.RootModule.Resources {
		if r.Address != e.address {
			continue
		}
		for name, value := range r.AttributeValues {
			if strings.Contains(fmt.Sprint(value), e.secret) {
				resp.Error = fmt.Errorf("%s.%s holds the write-only secret", e.address, name)
			}
		}
		return
	}
	resp.Error = fmt.Errorf("%s not in state", e.address)
}

// queryVersionChecks skips a query test on a CLI without list resources:
// Terraform before 1.14, and OpenTofu, which reports itself below 1.14 and
// has no `query` command.
var queryVersionChecks = []tfversion.TerraformVersionCheck{
	tfversion.SkipBelow(tfversion.Version1_14_0),
}

// queryConfig is a query step's configuration: one list block named test
// for listType, with include_resource as given.
func queryConfig(listType string, includeResource bool) string {
	return fmt.Sprintf(`
provider "multica" {}

list %q "test" {
  provider         = multica
  include_resource = %t
}
`, listType, includeResource)
}

// queryFinds is a query step that runs the list block for listType and
// expects the found identity among its results, and none of the hidden ones.
func queryFinds(listType string, found map[string]knownvalue.Check, hidden ...map[string]knownvalue.Check) resource.TestStep {
	checks := []querycheck.QueryResultCheck{querycheck.ExpectIdentity(listType+".test", found)}
	for _, identity := range hidden {
		checks = append(checks, querycheck.ExpectNoIdentity(listType+".test", identity))
	}
	return resource.TestStep{
		Query:             true,
		Config:            queryConfig(listType, false),
		QueryResultChecks: checks,
	}
}

// idOf is the identity of an object whose ID an earlier step captured.
func idOf(id *string) map[string]knownvalue.Check {
	return map[string]knownvalue.Check{"id": expectCaptured{from: id}}
}

// expectCaptured is a knownvalue.Check that expects the string an earlier
// step captured into from. It reads from when it checks, not when it is
// built, so a query step can name an ID a config step has not created yet.
type expectCaptured struct{ from *string }

// CheckValue fails unless value is the captured string.
func (c expectCaptured) CheckValue(value any) error {
	if value != *c.from {
		return fmt.Errorf("value = %v, want %q", value, *c.from)
	}
	return nil
}

// String names the check in failure messages.
func (c expectCaptured) String() string { return *c.from }
