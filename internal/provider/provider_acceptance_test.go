package provider

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func TestProvider_EveryDataSource_HasAnAcceptanceTest(t *testing.T) {
	//* Given
	ctx := t.Context()
	p, ok := New("test")().(*multicaProvider)
	if !ok {
		t.Fatal("New does not return a *multicaProvider")
	}
	var registered []string
	for _, newDataSource := range p.DataSources(ctx) {
		metadata := &datasource.MetadataResponse{}
		newDataSource().Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		registered = append(registered, metadata.TypeName)
	}

	//* When
	tested := dataSourcesWithAcceptanceTest(t)

	//* Then
	assertSameTypes(t, "data sources read in the acceptance test file named after them", tested, registered)
}

func TestProvider_EveryListResource_HasAQueryTest(t *testing.T) {
	//* Given
	ctx := t.Context()
	p, ok := New("test")().(*multicaProvider)
	if !ok {
		t.Fatal("New does not return a *multicaProvider")
	}
	var registered []string
	for _, newList := range p.ListResources(ctx) {
		metadata := &resource.MetadataResponse{}
		newList().Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "multica"}, metadata)
		registered = append(registered, metadata.TypeName)
	}

	//* When
	tested := listResourcesWithQueryTest(t)

	//* Then
	assertSameTypes(t, "list resources with a Query test", tested, registered)
}

// dataSourcesWithAcceptanceTest returns the data sources read by an
// acceptance test in the file named after them, as multica_agent is in
// internal/datasources/agent_e2e_test.go.
func dataSourcesWithAcceptanceTest(t *testing.T) []string {
	t.Helper()
	var tested []string
	for name, source := range readAcceptanceTests(t, "../datasources") {
		if strings.Contains(source, `data "multica_`+name+`"`) {
			tested = append(tested, "multica_"+name)
		}
	}
	return tested
}

// listResourcesWithQueryTest returns the list resources a Query test runs.
// A Query test names its list resource in queryStep or queryConfig. Its file
// may serve several objects, as label_attachment_e2e_test.go does.
func listResourcesWithQueryTest(t *testing.T) []string {
	t.Helper()
	queried := regexp.MustCompile(`query(?:Step|Config)\("(multica_\w+)"`)
	var tested []string
	for _, source := range readAcceptanceTests(t, "../resources") {
		for _, match := range queried.FindAllStringSubmatch(source, -1) {
			tested = append(tested, match[1])
		}
	}
	return tested
}

// readAcceptanceTests returns the source of each acceptance test file in
// dir that declares a test, keyed by the object the file is named after.
func readAcceptanceTests(t *testing.T, dir string) map[string]string {
	t.Helper()
	const suffix = "_e2e_test.go"
	files, err := filepath.Glob(filepath.Join(dir, "*"+suffix))
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(source), "\nfunc TestAcc") {
			sources[strings.TrimSuffix(filepath.Base(file), suffix)] = string(source)
		}
	}
	return sources
}

// assertSameTypes fails t unless got and want hold the same type names, in
// any order and however often each is repeated.
func assertSameTypes(t *testing.T, what string, got, want []string) {
	t.Helper()
	for _, name := range want {
		if !slices.Contains(got, name) {
			t.Errorf("%s lack %s, want every registered one", what, name)
		}
	}
	for _, name := range got {
		if !slices.Contains(want, name) {
			t.Errorf("%s include %s, want only registered ones", what, name)
		}
	}
}
