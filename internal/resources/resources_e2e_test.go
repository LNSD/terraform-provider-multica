package resources_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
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

// requireLeadAgentSupport skips an acceptance test on a server older than a
// project's Lead Agent.
func requireLeadAgentSupport(t *testing.T) {
	t.Helper()
	if acceptanceRun() && !serverHasLeadAgent(t) {
		t.Skipf("the server is older than Multica %s", client.ProjectLeadAgentSince.Original())
	}
}

// serverHasLeadAgent reports whether the acceptance server has a project's
// Lead Agent.
func serverHasLeadAgent(t *testing.T) bool {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	if err := multicaClient.ServerConfig.LoadVersion(t.Context()); err != nil {
		t.Fatal(err)
	}
	return multicaClient.Supports(client.ProjectLeadAgentSince)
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

// assertDestroyed fails t while get still finds a resource of resourceType
// from the final state, which resource.Test has destroyed before it
// returns. It fails too when the state holds no such resource, so a
// misspelt type cannot pass unchecked.
func assertDestroyed(t *testing.T, final *multicatest.State, resourceType string, get func(context.Context, *client.Client, string) error) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	for _, id := range final.IDs(t, resourceType) {
		if err := get(t.Context(), multicaClient, id); !client.IsNotFound(err) {
			t.Errorf("%s %s after destroy: err = %v, want 404", resourceType, id, err)
		}
	}
}

// assertLeftInPlace is assertDestroyed for a resource whose destroy only
// forgets the object: it fails t unless get still finds every resource of
// resourceType from the final state.
func assertLeftInPlace(t *testing.T, final *multicatest.State, resourceType string, get func(context.Context, *client.Client, string) error) {
	t.Helper()
	multicaClient := requireAcceptanceClient(t)
	for _, id := range final.IDs(t, resourceType) {
		if err := get(t.Context(), multicaClient, id); err != nil {
			t.Errorf("%s %s after destroy: %v, want it left in place", resourceType, id, err)
		}
	}
}

// recreation records the two steps every resource is tested with for an
// object that vanishes: apply a configuration, then remove the resource's
// object outside Terraform and apply again. Read must drop the object from
// state, so the second plan creates it.
//
// Three resources have no such test, because their object is part of the
// workspace and lasts as long as it does:
//   - multica_repos: the workspace's repository list, which can be empty but
//     not absent.
//   - multica_system_wakeup: the workspace's default for a rule Multica
//     defines, which can be changed but not deleted.
//   - multica_workspace_settings: the workspace's own settings.
type recreation struct {
	address    string
	created    *multicatest.State
	recreating *multicatest.Plan
	recreated  *multicatest.State
}

// newRecreation returns a recreation of the resource at address.
func newRecreation(address string) *recreation {
	return &recreation{
		address:    address,
		created:    multicatest.NewState("created"),
		recreating: multicatest.NewPlan("recreating"),
		recreated:  multicatest.NewState("recreated"),
	}
}

// steps applies config, calls remove, and applies config again. remove
// deletes, archives or detaches the object as a user would in Multica;
// attribute reads the resource's string attributes from the first step.
// A test may change the returned second step, for example to record more or
// to use another name.
func (r *recreation) steps(t *testing.T, config string, remove func(ctx context.Context, c *client.Client, attribute func(string) string) error) []resource.TestStep {
	t.Helper()
	return []resource.TestStep{
		{Config: config, ConfigStateChecks: []statecheck.StateCheck{r.created.Record()}},
		{
			PreConfig: func() {
				attribute := func(name string) string { return r.created.Attribute(t, r.address, name) }
				if err := remove(t.Context(), requireAcceptanceClient(t), attribute); err != nil {
					t.Fatalf("removing %s outside Terraform: %v", r.address, err)
				}
			},
			Config:            config,
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{r.recreating.Record()}},
			ConfigStateChecks: []statecheck.StateCheck{r.recreated.Record()},
		},
	}
}

// assertRecreated fails t unless the plan after the removal created the
// resource.
func (r *recreation) assertRecreated(t *testing.T) {
	t.Helper()
	r.recreating.Check(t, plancheck.ExpectResourceAction(r.address, plancheck.ResourceActionCreate))
}

// useOwnWorkspace points the test at a new workspace, named for object, with
// the session token of a new person who owns it, and deletes the workspace
// after the test. A test needs it to delete what Multica lets only people
// signed in to the app delete. The acceptance workspace's owner cannot stand
// in, since they may sign in only once a minute, and an invited person would
// show up in the member lists other tests read.
func useOwnWorkspace(t *testing.T, object string) {
	t.Helper()
	requireServerEnv(t)
	if !acceptanceRun() {
		return
	}
	name := testName(object)
	token := signIn(t.Context(), t, name+"@example.com")
	var workspace struct {
		ID string `json:"id"`
	}
	sendJSON(t.Context(), t, apiRequest{method: http.MethodPost, path: "/api/workspaces", token: token, body: map[string]string{"name": name, "slug": name}}, &workspace)
	t.Setenv(envToken, token)
	t.Setenv(envWorkspace, workspace.ID)
	t.Cleanup(func() {
		sendJSON(context.WithoutCancel(t.Context()), t, apiRequest{method: http.MethodDelete, path: "/api/workspaces/" + workspace.ID, token: token}, nil)
	})
}

// deleteInOwnWorkspace sends DELETE path as the person of useOwnWorkspace.
func deleteInOwnWorkspace(ctx context.Context, t *testing.T, path string) {
	t.Helper()
	sendJSON(ctx, t, apiRequest{method: http.MethodDelete, path: path, token: os.Getenv(envToken)}, nil)
}

// testVerificationCode is the fixed sign-in code a server started with
// APP_ENV=test accepts.
const testVerificationCode = "888888"

// signIn signs in as email with the fixed code a test server accepts,
// signing the person up if they are new, and returns the session's token.
func signIn(ctx context.Context, t *testing.T, email string) string {
	t.Helper()
	sendJSON(ctx, t, apiRequest{method: http.MethodPost, path: "/auth/send-code", body: map[string]string{"email": email}}, nil)
	var session struct {
		Token string `json:"token"`
	}
	sendJSON(ctx, t, apiRequest{method: http.MethodPost, path: "/auth/verify-code", body: map[string]string{"email": email, "code": testVerificationCode}}, &session)
	return session.Token
}

// apiRequest is a request the provider's client does not make: one sent as
// a person, with the token of their session, or to sign one in.
type apiRequest struct {
	method string
	path   string
	// token is the bearer token, "" for none.
	token string
	body  any
}

// sendJSON sends r to the acceptance server and decodes the response into
// out when not nil. It fails t on any error.
func sendJSON(ctx context.Context, t *testing.T, r apiRequest, out any) {
	t.Helper()
	encoded, err := json.Marshal(r.body)
	if err != nil {
		t.Fatalf("encode %s request: %v", r.path, err)
	}
	url := strings.TrimRight(os.Getenv(envServerURL), "/") + r.path
	request, err := http.NewRequestWithContext(ctx, r.method, url, bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("build %s request: %v", r.path, err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Workspace-ID", os.Getenv(envWorkspace))
	if r.token != "" {
		request.Header.Set("Authorization", "Bearer "+r.token)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", r.method, r.path, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		t.Fatalf("%s %s: HTTP %d", r.method, r.path, response.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(response.Body).Decode(out); err != nil {
			t.Fatalf("decode %s response: %v", r.path, err)
		}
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

// queryStep is a query step that runs the list block for listType, without
// the resources' state, and records its results into listed.
func queryStep(listType string, listed *multicatest.Query) resource.TestStep {
	return resource.TestStep{
		Query:             true,
		Config:            queryConfig(listType, false),
		QueryResultChecks: []querycheck.QueryResultCheck{listed.Record()},
	}
}

// expectFinds expects the found identity among the results of the list
// block for listType, and none of the hidden ones.
func expectFinds(listType string, found map[string]knownvalue.Check, hidden ...map[string]knownvalue.Check) []querycheck.QueryResultCheck {
	checks := []querycheck.QueryResultCheck{querycheck.ExpectIdentity(listType+".test", found)}
	for _, identity := range hidden {
		checks = append(checks, querycheck.ExpectNoIdentity(listType+".test", identity))
	}
	return checks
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
