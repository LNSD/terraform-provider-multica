package resources_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func propertyTextConfig(name, description, icon string) string {
	return fmt.Sprintf(`
resource "multica_property" "text" {
  name        = %q
  type        = "text"
  description = %q
  icon        = %q
}
`, name, description, icon)
}

func propertySelectConfig(name, options string) string {
	return fmt.Sprintf(`
resource "multica_property" "select" {
  name    = %q
  type    = "select"
  options = [%s]
}
`, name, options)
}

func TestAccProperty_TextCreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("text")
	created := multicatest.NewState("created")
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: propertyTextConfig(name, "first", "flag"), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{Config: propertyTextConfig(name+"-2", "second", "bug"), ConfigStateChecks: []statecheck.StateCheck{updated.Record()}},
		{ResourceName: "multica_property.text", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_property.text", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a property and never deletes it.
	created.Check(t,
		statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("type"), knownvalue.StringExact("text")),
		statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("options"), knownvalue.Null()),
	)
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("name"), knownvalue.StringExact(name+"-2")),
		statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("description"), knownvalue.StringExact("second")),
		statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("icon"), knownvalue.StringExact("bug")),
	)
	assertSameID(t, "multica_property.text", created, updated)
}

func TestAccProperty_ArchivedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("archived")
	vanished := newRecreation("multica_property.text")
	steps := vanished.steps(t, propertyTextConfig(name, "", ""),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Properties.Archive(ctx, client.PropertyID(attribute("id")))
		})
	// An archived property keeps its name, so the new one needs another. On a
	// property still in state this would plan an update, not a create.
	steps[1].Config = propertyTextConfig(name+"-2", "", "")

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a property and never deletes it.
	vanished.assertRecreated(t)
}

func TestAccProperty_SelectAddRemoveOption_KeepsOptionIDs(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("select")
	low := `{ name = "Low", color = "#22c55e" }`
	high := `{ name = "High", color = "#ef4444" }`
	created := multicatest.NewState("created")
	added := multicatest.NewState("added")
	removed := multicatest.NewState("removed")
	steps := []resource.TestStep{
		{Config: propertySelectConfig(name, low), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{Config: propertySelectConfig(name, high+", "+low), ConfigStateChecks: []statecheck.StateCheck{added.Record()}},
		{ResourceName: "multica_property.select", ImportState: true, ImportStateVerify: true},
		{Config: propertySelectConfig(name, low), ConfigStateChecks: []statecheck.StateCheck{removed.Record()}},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a property and never deletes it.
	// The Low option keeps its ID wherever it moves in the list.
	lowIDSame := statecheck.CompareValue(compare.ValuesSame())
	created.Check(t,
		statecheck.ExpectKnownValue("multica_property.select", tfjsonpath.New("options"), knownvalue.ListSizeExact(1)),
		lowIDSame.AddStateValue("multica_property.select", tfjsonpath.New("options").AtSliceIndex(0).AtMapKey("id")),
	)
	added.Check(t,
		statecheck.ExpectKnownValue("multica_property.select", tfjsonpath.New("options"), knownvalue.ListSizeExact(2)),
		statecheck.ExpectKnownValue("multica_property.select", tfjsonpath.New("options").AtSliceIndex(0).AtMapKey("name"), knownvalue.StringExact("High")),
		lowIDSame.AddStateValue("multica_property.select", tfjsonpath.New("options").AtSliceIndex(1).AtMapKey("id")),
	)
	removed.Check(t,
		statecheck.ExpectKnownValue("multica_property.select", tfjsonpath.New("options"), knownvalue.ListSizeExact(1)),
		lowIDSame.AddStateValue("multica_property.select", tfjsonpath.New("options").AtSliceIndex(0).AtMapKey("id")),
	)
	assertSameID(t, "multica_property.select", created, added, removed)
}

func TestAccProperty_OptionsOnTextType_FailsPlan(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	config := `
resource "multica_property" "text" {
  name    = "tf-acc-invalid"
  type    = "text"
  options = [{ name = "a", color = "#22c55e" }]
}
`
	var failed multicatest.Errors
	steps := []resource.TestStep{{Config: config, PlanOnly: true}}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the plan fails, so the test creates nothing.
	failed.Match(t, regexp.MustCompile(`A text property has no options`))
}

// checkPropertyArchived fails unless the property id is archived, which is
// what destroying the resource leaves.
func checkPropertyArchived(ctx context.Context, id string) error {
	multicaClient, err := acceptanceClient()
	if err != nil {
		return err
	}
	property, err := multicaClient.Properties.Get(ctx, client.PropertyID(id))
	if err != nil {
		return err
	}
	if !property.Archived {
		return fmt.Errorf("property %q is active after destroy, want it archived", id)
	}
	return nil
}

func TestAccProperty_TypeChangeUnderSameName_FailsPlan(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("retype")
	var failed multicatest.Errors
	steps := []resource.TestStep{
		{
			Config: propertyTextConfig(name, "", ""),
		},
		{
			Config: fmt.Sprintf(`
resource "multica_property" "text" {
  name = %q
  type = "number"
}
`, name),
			PlanOnly: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a property and never deletes it.
	failed.Match(t, regexp.MustCompile(`Property type cannot change under the same name`))
}

// An archived property keeps its name, so a property destroyed and created
// again under the same name is refused.
func TestAccProperty_RecreateSameNameAfterDestroy_IsRefused(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("reuse")
	var id string
	var failed multicatest.Errors
	steps := []resource.TestStep{
		{
			Config: propertyTextConfig(name, "", ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		{
			// Destroys the property: an empty configuration still needs the
			// provider, so declare nothing but a comment.
			Config: "# nothing\n",
		},
		{Config: propertyTextConfig(name, "", "")},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		ErrorCheck:               failed.Record,
		Steps:                    steps,
	})

	//* Then
	if err := checkPropertyArchived(t.Context(), id); err != nil {
		t.Error(err)
	}
	failed.Match(t, regexp.MustCompile(`name already exists`))
}

func TestAccProperty_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("propq")
	kept := fmt.Sprintf(`
resource "multica_property" "kept" {
  name = "%[1]s-kept"
  type = "text"
}
`, name)
	archived := fmt.Sprintf(`
resource "multica_property" "archived" {
  name = "%[1]s-archived"
  type = "text"
}
`, name)
	var keptID, archivedID string
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: kept + archived,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_property.kept", tfjsonpath.New("id"), captureString{into: &keptID}),
				statecheck.ExpectKnownValue("multica_property.archived", tfjsonpath.New("id"), captureString{into: &archivedID}),
			},
		},
		{
			// Destroying archived archives it on the server.
			Config: kept,
		},
		queryStep("multica_property", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	// No destroy assertion: the API archives a property and never deletes it.
	listed.Check(t, expectFinds("multica_property", idOf(&keptID), idOf(&archivedID))...)
}
