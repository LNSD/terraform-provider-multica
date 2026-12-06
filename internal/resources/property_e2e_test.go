package resources_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("multica_property.text", "id"),
				resource.TestCheckResourceAttr("multica_property.text", "type", "text"),
				resource.TestCheckNoResourceAttr("multica_property.text", "options"),
			),
		},
		{
			Config: propertyTextConfig(name+"-2", "second", "bug"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_property.text", "name", name+"-2"),
				resource.TestCheckResourceAttr("multica_property.text", "description", "second"),
				resource.TestCheckResourceAttr("multica_property.text", "icon", "bug"),
			),
		},
		{
			ResourceName:      "multica_property.text",
			ImportState:       true,
			ImportStateVerify: true,
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
}

func TestAccProperty_SelectAddRemoveOption_KeepsOptionIDs(t *testing.T) {
	//* Given
	name := fmt.Sprintf("tf-acc-select-%d", os.Getpid())
	low := `{ name = "Low", color = "#22c55e" }`
	high := `{ name = "High", color = "#ef4444" }`
	var lowID string
	steps := []resource.TestStep{
		{
			Config: propertySelectConfig(name, low),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_property.select", "options.#", "1"),
				resource.TestCheckResourceAttrWith("multica_property.select", "options.0.id", func(id string) error {
					lowID = id
					return nil
				}),
			),
		},
		{
			Config: propertySelectConfig(name, high+", "+low),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_property.select", "options.#", "2"),
				resource.TestCheckResourceAttr("multica_property.select", "options.0.name", "High"),
				resource.TestCheckResourceAttrWith("multica_property.select", "options.1.id", func(id string) error {
					if id != lowID {
						return fmt.Errorf("got Low option id %q, want %q", id, lowID)
					}
					return nil
				}),
			),
		},
		{
			ResourceName:      "multica_property.select",
			ImportState:       true,
			ImportStateVerify: true,
		},
		{
			Config: propertySelectConfig(name, low),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("multica_property.select", "options.#", "1"),
				resource.TestCheckResourceAttrWith("multica_property.select", "options.0.id", func(id string) error {
					if id != lowID {
						return fmt.Errorf("got Low option id %q, want %q", id, lowID)
					}
					return nil
				}),
			),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has run every step's Check and failed t on a mismatch.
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
			Check: resource.TestCheckResourceAttrWith("multica_property.text", "id", func(value string) error {
				id = value
				return nil
			}),
		},
		{
			// Destroys the property: an empty configuration still needs the
			// provider, so declare nothing but a comment.
			Config: "# nothing\n",
			Check: func(*terraform.State) error {
				return checkPropertyArchived(t.Context(), id)
			},
		},
		{
			Config:      propertyTextConfig(name, "", ""),
			ExpectError: regexp.MustCompile(`name already exists`),
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories,
		Steps:                    steps,
	})

	//* Then
	// resource.Test has failed t unless the second create was refused.
}
