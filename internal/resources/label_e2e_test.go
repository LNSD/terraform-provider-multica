package resources_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/querycheck/queryfilter"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/client"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

func labelConfig(name, color string) string {
	return fmt.Sprintf(`
resource "multica_label" "test" {
  resource_type = "agent"
  name          = %q
  description   = "terraform acceptance test"
  color         = %q
}
`, name, color)
}

func TestAccLabel_CreateUpdateImport_ConvergesWithConfig(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("label")
	created := multicatest.NewState("created")
	updated := multicatest.NewState("updated")
	steps := []resource.TestStep{
		{Config: labelConfig(name, "#3b82f6"), ConfigStateChecks: []statecheck.StateCheck{created.Record()}},
		{Config: labelConfig(name+"-2", "#ef4444"), ConfigStateChecks: []statecheck.StateCheck{updated.Record()}},
		{ResourceName: "multica_label.test", ImportState: true, ImportStateVerify: true},
		{ResourceName: "multica_label.test", ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
	}

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	created.Check(t,
		statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("id"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("resource_type"), knownvalue.StringExact("agent")),
		statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("color"), knownvalue.StringExact("#3b82f6")),
	)
	updated.Check(t,
		statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-2")),
		statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("color"), knownvalue.StringExact("#ef4444")),
	)
	assertSameID(t, "multica_label.test", created, updated)
	assertDestroyed(t, updated, "multica_label", getLabel)
}

func TestAccLabel_DeletedOutsideTerraform_IsCreatedAgain(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("label-deleted")
	vanished := newRecreation("multica_label.test")
	steps := vanished.steps(t, labelConfig(name, "#3b82f6"),
		func(ctx context.Context, c *client.Client, attribute func(string) string) error {
			return c.Labels.Delete(ctx, client.LabelID(attribute("id")))
		})

	//* When
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	vanished.assertRecreated(t)
	assertDestroyed(t, vanished.recreated, "multica_label", getLabel)
}

// getLabel is the lookup assertDestroyed runs for multica_label.
func getLabel(ctx context.Context, c *client.Client, id string) error {
	_, err := c.Labels.Get(ctx, client.LabelID(id))
	return err
}

func TestAccLabel_Query_FindsLabel(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("label-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: labelConfig(name, "#3b82f6"),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		queryStep("multica_label", listed),
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t, expectFinds("multica_label", idOf(&id))...)
	assertDestroyed(t, created, "multica_label", getLabel)
}

func TestAccLabel_QueryWithIncludeResource_ReturnsState(t *testing.T) {
	//* Given
	multicatest.RequireServer(t)
	name := multicatest.Name("label-state-query")
	var id string
	created := multicatest.NewState("created")
	listed := multicatest.NewQuery("listed")
	steps := []resource.TestStep{
		{
			Config: labelConfig(name, "#3b82f6"),
			ConfigStateChecks: []statecheck.StateCheck{
				created.Record(),
				statecheck.ExpectKnownValue("multica_label.test", tfjsonpath.New("id"), captureString{into: &id}),
			},
		},
		{
			Query:             true,
			Config:            queryConfig("multica_label", true),
			QueryResultChecks: []querycheck.QueryResultCheck{listed.Record()},
		},
	}

	//* When
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   queryVersionChecks,
		ProtoV6ProviderFactories: providerFactories,
		Steps:                    steps,
	})

	//* Then
	listed.Check(t,
		querycheck.ExpectResourceKnownValues("multica_label.test", queryfilter.ByResourceIdentity(idOf(&id)), []querycheck.KnownValueCheck{
			{Path: tfjsonpath.New("name"), KnownValue: knownvalue.StringExact(name)},
			{Path: tfjsonpath.New("resource_type"), KnownValue: knownvalue.StringExact("agent")},
			{Path: tfjsonpath.New("color"), KnownValue: knownvalue.StringExact("#3b82f6")},
		}),
	)
	assertDestroyed(t, created, "multica_label", getLabel)
}
