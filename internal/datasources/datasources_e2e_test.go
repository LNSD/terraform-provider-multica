package datasources_test

import (
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/LNSD/terraform-provider-multica/internal/provider"
)

// providerFactories serves the provider in-process to the test framework.
var providerFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"multica": providerserver.NewProtocol6WithError(provider.New("test")()),
}

// sameID checks that the data source found the object the resource created.
func sameID(dataSource, resource string) statecheck.StateCheck {
	return statecheck.CompareValuePairs(dataSource, tfjsonpath.New("id"), resource, tfjsonpath.New("id"), compare.ValuesSame())
}
