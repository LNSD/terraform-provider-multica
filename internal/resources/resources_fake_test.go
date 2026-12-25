package resources_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
	"github.com/LNSD/terraform-provider-multica/internal/provider"
)

// providerFactories serves the provider in-process to the test framework.
var providerFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"multica": providerserver.NewProtocol6WithError(provider.New("test")()),
}

// fakeWorkspaceID is the workspace the provider is pointed at.
const fakeWorkspaceID = "f51e759f-3104-4e9c-8d9c-15d12aef3087"

// startFakeMultica starts a fake Multica API and points the provider at it
// through the environment. The caller registers the routes it serves.
func startFakeMultica(t *testing.T) *multicatest.Server {
	t.Helper()
	server := multicatest.Start(t)
	t.Setenv(multicatest.EnvServerURL, server.URL)
	t.Setenv(multicatest.EnvToken, "mul_test")
	t.Setenv(multicatest.EnvWorkspace, fakeWorkspaceID)
	return server
}

// decodeBody returns the JSON object the request carries, empty when it
// carries none, as a GET or a DELETE.
func decodeBody(r *http.Request) map[string]any {
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	return body
}

// writeJSON writes value as the JSON answer.
func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
