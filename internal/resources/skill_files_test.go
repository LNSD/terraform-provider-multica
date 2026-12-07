package resources_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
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
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	t.Setenv("MULTICA_SERVER_URL", server.URL)
	t.Setenv("MULTICA_TOKEN", "mul_test")
	t.Setenv("MULTICA_WORKSPACE", "f51e759f-3104-4e9c-8d9c-15d12aef3087")
	return fake
}

func (f *skillServer) serve(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)

	switch {
	case r.URL.Path == "/api/config":
		_, _ = w.Write([]byte(`{"server_version":"v0.14.1"}`))
	case strings.HasPrefix(r.URL.Path, "/api/skills"):
		if r.Method == http.MethodPost && r.URL.Path == "/api/skills" {
			f.skill = body
			f.skill["id"] = fakeSkillID
			if _, ok := f.skill["files"]; !ok {
				f.skill["files"] = []any{}
			}
		} else if r.Method == http.MethodPut && r.URL.Path == "/api/skills/"+fakeSkillID {
			f.lastUpdate = body
			for key, value := range body {
				f.skill[key] = value
			}
		} else if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_ = json.NewEncoder(w).Encode(f.skill)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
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

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: skillWithFiles("a", "")},
			{
				PreConfig: fake.addFile("ui.md", "from the UI"),
				Config:    skillWithFiles("a", ""),
				PlanOnly:  true,
			},
		},
	})
}

func TestSkillUpdate_WithFilesUnset_SendsNoFilesAndKeepsThem(t *testing.T) {
	//* Given
	fake := newSkillServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: skillWithFiles("a", "")},
			{
				PreConfig: fake.addFile("ui.md", "from the UI"),
				Config:    skillWithFiles("b", ""),
				//* Then
				Check: resource.ComposeTestCheckFunc(
					func(*terraform.State) error {
						if _, ok := fake.lastUpdate["files"]; ok {
							t.Errorf("update sent files: %v", fake.lastUpdate["files"])
						}
						return nil
					},
					resource.TestCheckResourceAttr("multica_skill.test", "files.ui.md", "from the UI"),
				),
			},
		},
	})
}

func TestSkillUpdate_WithEmptyFiles_DeletesFileAddedOutsideTerraform(t *testing.T) {
	//* Given
	fake := newSkillServer(t)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: skillWithFiles("a", "  files = {}")},
			{
				PreConfig: fake.addFile("ui.md", "from the UI"),
				Config:    skillWithFiles("a", "  files = {}"),
				//* Then
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("multica_skill.test", "files.%", "0"),
					func(*terraform.State) error {
						if files, _ := fake.skill["files"].([]any); len(files) != 0 {
							t.Errorf("server still has files: %v", files)
						}
						return nil
					},
				),
			},
		},
	})
}

func TestSkillUpdate_RemovingSourceDirWithFilesUnset_KeepsFiles(t *testing.T) {
	//* Given
	newSkillServer(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "run.sh"), []byte("echo"), 0o600); err != nil {
		t.Fatal(err)
	}
	withDir := skillWithFiles("a", `  source_dir = "`+filepath.ToSlash(dir)+`"`)

	//* When
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{
			{Config: withDir},
			{
				Config: skillWithFiles("a", ""),
				//* Then
				Check: resource.TestCheckResourceAttr("multica_skill.test", "files.run.sh", "echo"),
			},
		},
	})
}
