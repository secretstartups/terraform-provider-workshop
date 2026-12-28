package provider

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// testAccProtoV6ProviderFactories instantiates the provider during
// acceptance testing. Terraform CLI calls the factory once per command.
var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"workshop": providerserver.NewProtocol6WithError(New("test")()),
}

// testAccPreCheck requires a real Workshop API endpoint, token and
// organization: acceptance tests run real create/read/update/delete cycles
// against a dedicated staging organization, never mocks (see the "Open
// items" section of the provider's README).
func testAccPreCheck(t *testing.T) {
	for _, env := range []string{envEndpoint, envAPIToken, envOrganizationID} {
		if os.Getenv(env) == "" {
			t.Fatalf("%s must be set for acceptance tests", env)
		}
	}
}
