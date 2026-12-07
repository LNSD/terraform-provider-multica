package resources_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/internal/client"
)

// acceptanceClient is a client for the server and workspace the acceptance
// tests run against.
func acceptanceClient() (*client.Client, error) {
	return client.New(client.Config{
		ServerURL:   os.Getenv("MULTICA_SERVER_URL"),
		Token:       os.Getenv("MULTICA_TOKEN"),
		WorkspaceID: client.WorkspaceID(os.Getenv("MULTICA_WORKSPACE")),
	})
}

// checkDestroyed is a CheckDestroy that fails while get still finds a
// resource of resourceType from the final state.
func checkDestroyed(t *testing.T, resourceType string, get func(context.Context, *client.Client, string) error) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		multicaClient, err := acceptanceClient()
		if err != nil {
			return err
		}
		for _, rs := range s.RootModule().Resources {
			if rs.Type != resourceType {
				continue
			}
			if err := get(t.Context(), multicaClient, rs.Primary.ID); !client.IsNotFound(err) {
				return fmt.Errorf("%s %s after destroy: err = %v, want 404", resourceType, rs.Primary.ID, err) //nolint:errorlint // err may be nil, and the message only reports it
			}
		}
		return nil
	}
}

// checkLeftInPlace is a CheckDestroy for a resource whose destroy only
// forgets the object: it fails unless get still finds every resource of
// resourceType from the final state.
func checkLeftInPlace(t *testing.T, resourceType string, get func(context.Context, *client.Client, string) error) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		multicaClient, err := acceptanceClient()
		if err != nil {
			return err
		}
		for _, rs := range s.RootModule().Resources {
			if rs.Type != resourceType {
				continue
			}
			if err := get(t.Context(), multicaClient, rs.Primary.ID); err != nil {
				return fmt.Errorf("%s %s after destroy: %w, want it left in place", resourceType, rs.Primary.ID, err)
			}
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

// checkNotInState fails when any attribute of the resource at address holds
// secret, so a write-only value has not leaked into state.
func checkNotInState(address, secret string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("%s not in state", address)
		}
		for name, value := range rs.Primary.Attributes {
			if strings.Contains(value, secret) {
				return fmt.Errorf("%s.%s holds the write-only secret", address, name)
			}
		}
		return nil
	}
}
