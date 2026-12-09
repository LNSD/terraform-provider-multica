package resources_test

import (
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

const fakeSkillID = "s0000000-0000-4000-8000-000000000001"

// skillServer is a fake Multica API that serves one skill and applies the
// fields of each update, as Multica does: files present replace them all,
// files absent keep them. It keeps the last update body.
type skillServer struct {
	mutex      sync.Mutex
	skill      map[string]any
	lastUpdate map[string]any
}

func newSkillServer(t *testing.T) *skillServer {
	t.Helper()
	fake := &skillServer{}
	server := startFakeMultica(t)
	server.Handle("POST /api/skills", fake.create)
	server.Handle("GET /api/skills/"+fakeSkillID, fake.get)
	server.Handle("PUT /api/skills/"+fakeSkillID, fake.update)
	server.AnswerJSON("DELETE /api/skills/"+fakeSkillID, http.StatusNoContent, nil)
	return fake
}

func (f *skillServer) create(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.skill = decodeBody(r)
	f.skill["id"] = fakeSkillID
	if _, ok := f.skill["files"]; !ok {
		f.skill["files"] = []any{}
	}
	writeJSON(w, f.skill)
}

func (f *skillServer) get(w http.ResponseWriter, _ *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	writeJSON(w, f.skill)
}

func (f *skillServer) update(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := decodeBody(r)
	f.lastUpdate = body
	maps.Copy(f.skill, body)
	writeJSON(w, f.skill)
}

// lastUpdateField returns a field of the last update, and whether the update
// sent it.
func (f *skillServer) lastUpdateField(key string) (any, bool) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	value, sent := f.lastUpdate[key]
	return value, sent
}

// files returns the skill's supporting files as the server holds them.
func (f *skillServer) files() []any {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	files, _ := f.skill["files"].([]any)
	return files
}

// addFile adds a supporting file as the UI would.
func (f *skillServer) addFile(filePath, content string) func() {
	return func() {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		files, _ := f.skill["files"].([]any)
		f.skill["files"] = append(files, map[string]any{"path": filePath, "content": content})
	}
}

func skillWithFiles(content, extra string) string {
	return `
resource "multica_skill" "test" {
  name    = "s"
  content = "` + content + `"
` + extra + `
}
`
}

func TestSkillPlan_WithFilesUnsetAndFileAddedOutsideTerraform_PlansNoChange(t *testing.T) {
	//* Given
	fake := newSkillServer(t)
	planned := multicatest.NewPlan("planned")
	steps := []resource.TestStep{
		{Config: skillWithFiles("a", "")},
		{
			PreConfig:        fake.addFile("ui.md", "from the UI"),
			Config:           skillWithFiles("a", ""),
			PlanOnly:         true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{planned.Record()}},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	planned.Check(t, plancheck.ExpectEmptyPlan())
}

func TestSkillUpdate_WithFilesUnset_SendsNoFilesAndKeepsThem(t *testing.T) {
	//* Given
	fake := newSkillServer(t)
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: skillWithFiles("a", "")},
		{
			PreConfig:         fake.addFile("ui.md", "from the UI"),
			Config:            skillWithFiles("b", ""),
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	updated.Check(t, statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files").AtMapKey("ui.md"), knownvalue.StringExact("from the UI")))
	if files, sent := fake.lastUpdateField("files"); sent {
		t.Errorf("update sent files: %v", files)
	}
}

func TestSkillUpdate_WithEmptyFiles_DeletesFileAddedOutsideTerraform(t *testing.T) {
	//* Given
	fake := newSkillServer(t)
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: skillWithFiles("a", "  files = {}")},
		{
			PreConfig:         fake.addFile("ui.md", "from the UI"),
			Config:            skillWithFiles("a", "  files = {}"),
			ConfigStateChecks: []statecheck.StateCheck{updated.Record()},
		},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	updated.Check(t, statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files"), knownvalue.MapSizeExact(0)))
	if files := fake.files(); len(files) != 0 {
		t.Errorf("server still has files: %v", files)
	}
}

func TestSkillUpdate_RemovingSourceDirWithFilesUnset_KeepsFiles(t *testing.T) {
	//* Given
	newSkillServer(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "run.sh"), []byte("echo"), 0o600); err != nil {
		t.Fatal(err)
	}
	withDir := skillWithFiles("a", `  source_dir = "`+filepath.ToSlash(dir)+`"`)
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: withDir},
		{Config: skillWithFiles("a", ""), ConfigStateChecks: []statecheck.StateCheck{updated.Record()}},
	}

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	updated.Check(t, statecheck.ExpectKnownValue("multica_skill.test", tfjsonpath.New("files").AtMapKey("run.sh"), knownvalue.StringExact("echo")))
}
