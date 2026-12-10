package resources_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const fakeMCPServerID = "m0000000-0000-4000-8000-000000000001"

// mcpServerServer is a fake Multica API that serves one library MCP server
// and keeps the body of the last update it received.
type mcpServerServer struct {
	mutex      sync.Mutex
	name       string
	lastUpdate map[string]any
}

func newMCPServerServer(t *testing.T) *mcpServerServer {
	t.Helper()
	fake := &mcpServerServer{}
	server := startFakeMultica(t)
	library := "/api/workspaces/" + fakeWorkspaceID + "/mcp-servers"
	server.Handle("POST "+library, fake.create)
	server.Handle("GET "+library, fake.list)
	server.Handle("PUT "+library+"/"+fakeMCPServerID, fake.update)
	server.AnswerJSON("DELETE "+library+"/"+fakeMCPServerID, http.StatusNoContent, nil)
	return fake
}

func (f *mcpServerServer) create(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.name, _ = decodeBody(r)["name"].(string)
	writeJSON(w, f.response())
}

func (f *mcpServerServer) list(w http.ResponseWriter, _ *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	writeJSON(w, []any{f.response()})
}

func (f *mcpServerServer) update(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.lastUpdate = decodeBody(r)
	if name, ok := f.lastUpdate["name"].(string); ok {
		f.name = name
	}
	writeJSON(w, f.response())
}

// response is the server as Multica answers it, without its config. The
// caller holds the lock.
func (f *mcpServerServer) response() map[string]any {
	return map[string]any{"id": fakeMCPServerID, "name": f.name, "transport": "http"}
}

// lastUpdateField returns a field of the last update, and whether the update
// sent it.
func (f *mcpServerServer) lastUpdateField(key string) (any, bool) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	value, sent := f.lastUpdate[key]
	return value, sent
}

func mcpServerWithConfigWO(name string, version int) string {
	return fmt.Sprintf(`
resource "multica_mcp_server" "test" {
  name              = %q
  config_wo         = jsonencode({ url = "https://example.com/mcp" })
  config_wo_version = %d
}
`, name, version)
}

func TestMCPServerUpdate_WithConfigWOVersionUnchanged_DoesNotSendIt(t *testing.T) {
	//* Given
	fake := newMCPServerServer(t)
	steps := []resource.TestStep{
		{Config: mcpServerWithConfigWO("one", 1)},
		{Config: mcpServerWithConfigWO("two", 1)},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	if config, sent := fake.lastUpdateField("config"); sent {
		t.Errorf("update sent config = %v, want not sent", config)
	}
}

func TestMCPServerUpdate_WithConfigWOVersionChanged_SendsIt(t *testing.T) {
	//* Given
	fake := newMCPServerServer(t)
	steps := []resource.TestStep{
		{Config: mcpServerWithConfigWO("one", 1)},
		{Config: mcpServerWithConfigWO("one", 2)},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	if _, sent := fake.lastUpdateField("config"); !sent {
		t.Error("update did not send config, want sent")
	}
}
