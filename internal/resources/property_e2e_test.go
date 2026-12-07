package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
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
	name := fmt.Sprintf("tf-acc-text-%d", os.Getpid())
	steps := []resource.TestStep{
		{
			Config: propertyTextConfig(name, "first", "flag"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("id"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("type"), knownvalue.StringExact("text")),
				statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("options"), knownvalue.Null()),
			},
		},
		{
			Config: propertyTextConfig(name+"-2", "second", "bug"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("name"), knownvalue.StringExact(name+"-2")),
				statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("description"), knownvalue.StringExact("second")),
				statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("icon"), knownvalue.StringExact("bug")),
			},
		},
		{
			ResourceName:      "multica_property.text",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			ResourceName:    "multica_property.text",
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives a property and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccProperty_SelectAddRemoveOption_KeepsOptionIDs(t *testing.T) {
	//* Given
	name := fmt.Sprintf("tf-acc-select-%d", os.Getpid())
	low := `{ name = "Low", color = "#22c55e" }`
	high := `{ name = "High", color = "#ef4444" }`
	// The Low option keeps its ID wherever it moves in the list.
	lowIDSame := statecheck.CompareValue(compare.ValuesSame())
	steps := []resource.TestStep{
		{
			Config: propertySelectConfig(name, low),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_property.select", tfjsonpath.New("options"), knownvalue.ListSizeExact(1)),
				lowIDSame.AddStateValue("multica_property.select", tfjsonpath.New("options").AtSliceIndex(0).AtMapKey("id")),
			},
		},
		{
			Config: propertySelectConfig(name, high+", "+low),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_property.select", tfjsonpath.New("options"), knownvalue.ListSizeExact(2)),
				statecheck.ExpectKnownValue("multica_property.select", tfjsonpath.New("options").AtSliceIndex(0).AtMapKey("name"), knownvalue.StringExact("High")),
				lowIDSame.AddStateValue("multica_property.select", tfjsonpath.New("options").AtSliceIndex(1).AtMapKey("id")),
			},
		},
		{
			ResourceName:      "multica_property.select",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			Config: propertySelectConfig(name, low),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_property.select", tfjsonpath.New("options"), knownvalue.ListSizeExact(1)),
				lowIDSame.AddStateValue("multica_property.select", tfjsonpath.New("options").AtSliceIndex(0).AtMapKey("id")),
			},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives a property and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's state checks and failed t on a mismatch.
}

func TestAccProperty_OptionsOnTextType_FailsAtPlan(t *testing.T) {
	//* Given
	config := `
resource "multica_property" "text" {
  name    = "tf-acc-invalid"
  type    = "text"
  options = [{ name = "a", color = "#22c55e" }]
}
`

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives a property and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps: []resource.TestStep{{
			Config:      config,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`A text property has no options`),
		}},
	})

	//* Then
	// resource.Test has failed t unless the plan was refused.
}

// checkPropertyArchived fails unless the property id is archived, which is
// what destroying the resource leaves.
func checkPropertyArchived(ctx context.Context, id string) error {
	multicaClient, err := client.New(client.Config{
		ServerURL:   os.Getenv("MULTICA_SERVER_URL"),
		Token:       os.Getenv("MULTICA_TOKEN"),
		WorkspaceID: client.WorkspaceID(os.Getenv("MULTICA_WORKSPACE")),
	})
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

func TestAccProperty_TypeChangeUnderSameName_FailsAtPlan(t *testing.T) {
	//* Given
	name := fmt.Sprintf("tf-acc-retype-%d", os.Getpid())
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
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Property type cannot change under the same name`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives a property and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the type change was refused at plan.
}

// An archived property keeps its name, so a property destroyed and created
// again under the same name is refused.
func TestAccProperty_RecreateSameNameAfterDestroy_IsRefused(t *testing.T) {
	//* Given
	name := fmt.Sprintf("tf-acc-reuse-%d", os.Getpid())
	var id string
	steps := []resource.TestStep{
		{
			Config: propertyTextConfig(name, "", ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("multica_property.text", tfjsonpath.New("id"), captureString{&id}),
			},
		},
		{
			// Destroys the property: an empty configuration still needs the
			// provider, so declare nothing but a comment.
			Config: "# nothing\n",
		},
		{
			PreConfig: func() {
				if err := checkPropertyArchived(t.Context(), id); err != nil {
					t.Error(err)
				}
			},
			Config:      propertyTextConfig(name, "", ""),
			ExpectError: regexp.MustCompile(`name already exists`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		// No CheckDestroy: the API archives a property and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the second create was refused.
}

func TestAccProperty_Query_ListsLiveAndOmitsArchived(t *testing.T) {
	//* Given
	name := fmt.Sprintf("tf-acc-propq-%d", os.Getpid())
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
		queryFinds("multica_property", idOf(&keptID), idOf(&archivedID)),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: queryVersionChecks,
		// No CheckDestroy: the API archives a property and never deletes it.
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run the query checks and failed t on a mismatch.
}
