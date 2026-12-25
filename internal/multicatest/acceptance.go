package multicatest

import (
	"fmt"
	"os"
	"testing"
)

// The variables an acceptance test reads: the server, token and workspace it
// runs against, the runtime it creates agents on, and the email of the user
// who owns the workspace. `just test-acceptance-workspace` prints them.
const (
	EnvServerURL   = "MULTICA_SERVER_URL"
	EnvToken       = "MULTICA_TOKEN"
	EnvWorkspace   = "MULTICA_WORKSPACE"
	EnvRuntimeID   = "MULTICA_TEST_RUNTIME_ID"
	EnvMemberEmail = "MULTICA_TEST_MEMBER_EMAIL"
)

// AcceptanceRun reports whether this is an acceptance run, one with TF_ACC set.
func AcceptanceRun() bool {
	return os.Getenv("TF_ACC") != ""
}

// Name returns a name unique to this test process, so runs against a shared
// server do not see each other's objects.
func Name(object string) string {
	return fmt.Sprintf("tf-acc-%s-%d", object, os.Getpid())
}

// RequireServer fails an acceptance run that does not name the server, token
// and workspace to use. Outside an acceptance run it does nothing, and
// resource.Test skips the test.
func RequireServer(t *testing.T) {
	t.Helper()
	requireEnv(t, EnvServerURL, EnvToken, EnvWorkspace)
}

// RequireRuntimeID is RequireServer for a test that creates agents. It
// returns the runtime to create them on.
func RequireRuntimeID(t *testing.T) string {
	t.Helper()
	RequireServer(t)
	requireEnv(t, EnvRuntimeID)
	return os.Getenv(EnvRuntimeID)
}

// RequireMemberEmail is RequireServer for a test that needs a member of the
// workspace. It returns the owner's email.
func RequireMemberEmail(t *testing.T) string {
	t.Helper()
	RequireServer(t)
	requireEnv(t, EnvMemberEmail)
	return os.Getenv(EnvMemberEmail)
}

func requireEnv(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if os.Getenv(name) == "" && AcceptanceRun() {
			t.Fatalf("%s must be set for acceptance tests", name)
		}
	}
}
