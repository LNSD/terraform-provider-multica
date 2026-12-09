package resources_test

import (
	"maps"
	"net/http"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

const (
	fakeAgentID   = "a0000000-0000-4000-8000-000000000001"
	fakeAgentPath = "/api/agents/" + fakeAgentID
)

// agentServer is a fake Multica API that serves one agent and its
// environment variables, and applies the fields of each update, as Multica
// does.
//
// The test reads and changes its state through the methods below, which
// lock it: the server handles the provider's requests meanwhile. Only the
// state a test starts from is set on the fields, before it runs.
type agentServer struct {
	server *multicatest.Server

	mutex sync.Mutex
	agent map[string]any
	env   map[string]any
	// lastUpdate is the body of the last agent update.
	lastUpdate map[string]any
	// agentWrites counts the writes that create or change the agent;
	// archiving it, which the test framework does at the end, is not counted.
	agentWrites int
	// envCalls counts the calls to the env endpoint.
	envCalls int
	// redact answers custom_args redacted, as Multica does for a member who
	// may not read them.
	redact bool
	// refuseEnv refuses the env endpoint, as Multica does for a member who
	// is not the agent's owner or a workspace admin.
	refuseEnv bool
}

func newAgentServer(t *testing.T) *agentServer {
	t.Helper()
	fake := &agentServer{server: startFakeMultica(t), env: map[string]any{}}
	fake.server.Handle("POST /api/agents", fake.create)
	fake.server.Handle("GET "+fakeAgentPath, fake.get)
	fake.server.Handle("PUT "+fakeAgentPath, fake.update)
	fake.server.Handle("PUT "+fakeAgentPath+"/skills", fake.setSkills)
	fake.server.Handle("POST "+fakeAgentPath+"/archive", fake.archive)
	fake.server.Handle(fakeAgentPath+"/env", fake.serveEnv)
	return fake
}

func (f *agentServer) create(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := decodeBody(r)
	f.agentWrites++
	if env, ok := body["custom_env"].(map[string]any); ok {
		f.env = env
	}
	delete(body, "custom_env")
	f.agent = body
	f.agent["id"] = fakeAgentID
	f.agent["max_concurrent_tasks"] = 1
	f.agent["skills"] = []any{}
	if _, ok := f.agent["custom_args"]; !ok {
		f.agent["custom_args"] = []any{}
	}
	writeJSON(w, f.response())
}

func (f *agentServer) get(w http.ResponseWriter, _ *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	writeJSON(w, f.response())
}

func (f *agentServer) update(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := decodeBody(r)
	f.agentWrites++
	f.lastUpdate = body
	maps.Copy(f.agent, body)
	writeJSON(w, f.response())
}

func (f *agentServer) setSkills(w http.ResponseWriter, _ *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.agentWrites++
	w.WriteHeader(http.StatusNoContent)
}

func (f *agentServer) archive(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (f *agentServer) serveEnv(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.envCalls++
	if f.refuseEnv {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"forbidden"}`))
		return
	}
	if r.Method == http.MethodPut {
		f.agentWrites++
		f.env, _ = decodeBody(r)["custom_env"].(map[string]any)
	}
	writeJSON(w, map[string]any{"custom_env": f.env})
}

// response is the agent as Multica answers it. The caller holds the lock.
func (f *agentServer) response() map[string]any {
	response := map[string]any{"has_custom_env": len(f.env) > 0}
	maps.Copy(response, f.agent)
	if f.redact {
		response["custom_args"] = []any{"--token", "****"}
		response["custom_args_redacted"] = true
	}
	return response
}

// setAgentField sets a field of the agent as the UI would.
func (f *agentServer) setAgentField(key string, value any) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.agent[key] = value
}

// agentField returns a field of the agent as the server holds it.
func (f *agentServer) agentField(key string) any {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.agent[key]
}

// lastUpdateField returns a field of the last agent update, and whether the
// update sent it.
func (f *agentServer) lastUpdateField(key string) (any, bool) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	value, sent := f.lastUpdate[key]
	return value, sent
}

// writes returns the number of writes that created or changed the agent.
func (f *agentServer) writes() int {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.agentWrites
}

// envValue returns a variable of the agent's environment.
func (f *agentServer) envValue(key string) any {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.env[key]
}

// setEnvOutside sets the agent's variables as the UI would, and resets the
// call count so a test sees only the calls Terraform made after it.
func (f *agentServer) setEnvOutside() {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.env = map[string]any{"SECRET": "from-ui"}
	f.envCalls = 0
}

// resetEnvCalls resets the count of calls to the env endpoint.
func (f *agentServer) resetEnvCalls() {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.envCalls = 0
}

// refuseEnvCalls makes the env endpoint refuse every later call.
func (f *agentServer) refuseEnvCalls() {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.refuseEnv = true
}

func (f *agentServer) checkEnvCalls(t *testing.T, want int) func(*terraform.State) error {
	t.Helper()
	return func(*terraform.State) error {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		if f.envCalls != want {
			t.Errorf("env endpoint calls = %d, want %d", f.envCalls, want)
		}
		return nil
	}
}

func (f *agentServer) checkMcpConfig(t *testing.T, wantSet bool) func(*terraform.State) error {
	t.Helper()
	return func(*terraform.State) error {
		mcpConfig := f.agentField("mcp_config")
		if got := mcpConfig != nil; got != wantSet {
			t.Errorf("server mcp_config = %v, want set = %v", mcpConfig, wantSet)
		}
		return nil
	}
}
