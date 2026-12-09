//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/internal/provider"
)

// verificationCode is the fixed sign-in code a server started with
// APP_ENV=test accepts, so sign-in needs no email.
const verificationCode = "888888"

var providerFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"multica": providerserver.NewProtocol6WithError(provider.New("e2e")()),
}

// e2eRuntimeEnv names the variable holding the ID of the runtime that
// createWorkspace registers.
const e2eRuntimeEnv = "MULTICA_E2E_RUNTIME_ID"

func TestMain(m *testing.M) {
	os.Exit(run(context.Background(), m))
}

// run starts the server, points the provider and the CLI at a fresh
// workspace on it, and runs the tests. The containers are removed on return.
func run(ctx context.Context, m *testing.M) int {
	cliPath := os.Getenv("MULTICA_E2E_CLI")
	if cliPath == "" {
		fmt.Fprintln(os.Stderr, "MULTICA_E2E_CLI is not set; run the suite with `just test-e2e`")
		return 1
	}

	serverURL, stop, err := startServer(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "starting the Multica server:", err)
		return 1
	}
	defer stop()

	workspace, err := createWorkspace(ctx, serverURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "creating the test workspace:", err)
		return 1
	}

	// The provider reads its configuration from these variables, and
	// terraform-plugin-testing runs only with TF_ACC set. newCLI reads them
	// too, so the CLI talks to the same workspace.
	env := map[string]string{
		"MULTICA_SERVER_URL": serverURL,
		"MULTICA_TOKEN":      workspace.Token,
		"MULTICA_WORKSPACE":  workspace.ID,
		"TF_ACC":             "1",
		// Not read by the provider: tests put agents on this runtime.
		e2eRuntimeEnv: workspace.RuntimeID,
	}
	for name, value := range env {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintf(os.Stderr, "setting %s: %v\n", name, err)
			return 1
		}
	}

	return m.Run()
}

// newCLI returns a CLI for the workspace TestMain prepared, with its own
// empty HOME so it never reads the developer's profiles.
func newCLI(t *testing.T) *multicacli.CLI {
	t.Helper()
	return &multicacli.CLI{
		Path:        os.Getenv("MULTICA_E2E_CLI"),
		ServerURL:   os.Getenv("MULTICA_SERVER_URL"),
		Token:       os.Getenv("MULTICA_TOKEN"),
		WorkspaceID: os.Getenv("MULTICA_WORKSPACE"),
		Home:        t.TempDir(),
	}
}

// expectUpdateInPlace expects the plan to update each resource at addresses
// in place, not replace it, so the provider's Update is what changes the
// server.
func expectUpdateInPlace(addresses ...string) resource.ConfigPlanChecks {
	var checks []plancheck.PlanCheck
	for _, address := range addresses {
		checks = append(checks, plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate))
	}
	return resource.ConfigPlanChecks{PreApply: checks}
}

// startServer starts PostgreSQL and the Multica backend release the client
// targets on a private network. It returns the backend's URL and a function
// that removes the containers.
func startServer(ctx context.Context) (string, func(), error) {
	version, err := os.ReadFile("../internal/client/UPSTREAM_VERSION")
	if err != nil {
		return "", nil, err
	}

	// Every created network and container adds its removal here. stop runs
	// them newest first, both after a failed start and at the end of the run.
	var removals []func() error
	stop := func() {
		for i := len(removals) - 1; i >= 0; i-- {
			if err := removals[i](); err != nil {
				fmt.Fprintln(os.Stderr, "removing the e2e server:", err)
			}
		}
	}

	net, err := network.New(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("creating the network: %w", err)
	}
	removals = append(removals, func() error { return net.Remove(ctx) })

	postgres, err := testcontainers.Run(ctx, "pgvector/pgvector:pg17",
		network.WithNetwork([]string{"postgres"}, net),
		testcontainers.WithEnv(map[string]string{
			"POSTGRES_DB":       "multica",
			"POSTGRES_USER":     "multica",
			"POSTGRES_PASSWORD": "multica",
		}),
		// PostgreSQL logs this line once for its init run and once when it
		// is really up.
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
		),
	)
	// Run returns the container even when it fails to become ready, so it
	// must still be removed.
	removals = append(removals, func() error { return testcontainers.TerminateContainer(postgres) })
	if err != nil {
		stop()
		return "", nil, fmt.Errorf("starting PostgreSQL: %w", err)
	}

	backend, err := testcontainers.Run(ctx,
		"ghcr.io/multica-ai/multica-backend:"+strings.TrimSpace(string(version)),
		network.WithNetwork([]string{"backend"}, net),
		testcontainers.WithExposedPorts("8080/tcp"),
		testcontainers.WithEnv(map[string]string{
			"DATABASE_URL":                  "postgres://multica:multica@postgres:5432/multica?sslmode=disable",
			"JWT_SECRET":                    "e2e-only-secret-not-used-anywhere-else",
			"APP_ENV":                       "test",
			"MULTICA_DEV_VERIFICATION_CODE": verificationCode,
		}),
		testcontainers.WithWaitStrategy(
			wait.ForHTTP("/healthz").WithPort("8080/tcp").WithStartupTimeout(2*time.Minute),
		),
	)
	removals = append(removals, func() error { return testcontainers.TerminateContainer(backend) })
	if err != nil {
		stop()
		return "", nil, fmt.Errorf("starting the Multica backend: %w", err)
	}

	endpoint, err := backend.PortEndpoint(ctx, "8080/tcp", "http")
	if err != nil {
		stop()
		return "", nil, fmt.Errorf("reading the backend endpoint: %w", err)
	}
	return endpoint, stop, nil
}

// testWorkspace is what createWorkspace prepares for the suite.
type testWorkspace struct {
	ID string
	// Token is a personal access token of the workspace owner.
	Token string
	// RuntimeID is a runtime agents can be created on.
	RuntimeID string
}

// createWorkspace signs in to a fresh server and creates a workspace, a
// personal access token and a runtime.
// The runtime is registered the way a daemon registers one; no daemon runs,
// so agents can be created on it but never execute a task.
func createWorkspace(ctx context.Context, serverURL string) (testWorkspace, error) {
	session, err := signIn(ctx, serverURL, "e2e@example.com")
	if err != nil {
		return testWorkspace{}, err
	}

	var workspace struct {
		ID string `json:"id"`
	}
	err = post(ctx, serverURL+"/api/workspaces", session,
		map[string]string{"name": "E2E", "slug": "e2e"}, &workspace)
	if err != nil {
		return testWorkspace{}, err
	}

	var token struct {
		Token string `json:"token"`
	}
	err = post(ctx, serverURL+"/api/tokens", session, map[string]string{"name": "e2e"}, &token)
	if err != nil {
		return testWorkspace{}, err
	}

	var daemon struct {
		Runtimes []struct {
			ID string `json:"id"`
		} `json:"runtimes"`
	}
	type registration struct {
		WorkspaceID string              `json:"workspace_id"`
		DaemonID    string              `json:"daemon_id"`
		DeviceName  string              `json:"device_name"`
		Runtimes    []map[string]string `json:"runtimes"`
	}
	err = post(ctx, serverURL+"/api/daemon/register", token.Token, registration{
		WorkspaceID: workspace.ID,
		DaemonID:    "e2e",
		DeviceName:  "e2e",
		Runtimes: []map[string]string{
			{"name": "e2e", "type": "claude", "version": "0", "status": "online"},
		},
	}, &daemon)
	if err != nil {
		return testWorkspace{}, err
	}
	if len(daemon.Runtimes) == 0 {
		return testWorkspace{}, fmt.Errorf("registering the runtime: the server returned none")
	}

	return testWorkspace{ID: workspace.ID, Token: token.Token, RuntimeID: daemon.Runtimes[0].ID}, nil
}

// signIn signs in to the server as email with verificationCode, creating
// the user on first sign-in, and returns the session token.
func signIn(ctx context.Context, serverURL, email string) (string, error) {
	err := post(ctx, serverURL+"/auth/send-code", "", map[string]string{"email": email}, nil)
	if err != nil {
		return "", err
	}
	var session struct {
		Token string `json:"token"`
	}
	err = post(ctx, serverURL+"/auth/verify-code", "",
		map[string]string{"email": email, "code": verificationCode}, &session)
	if err != nil {
		return "", err
	}
	return session.Token, nil
}

// post sends body as JSON to url and decodes the response into out, unless
// out is nil. A non-2xx answer is an error naming the URL.
func post(ctx context.Context, url, bearer string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("POST %s: %w", url, err)
	}
	// Closed after the status check and any decode; a close error adds nothing to that result.
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("POST %s: %s", url, resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
