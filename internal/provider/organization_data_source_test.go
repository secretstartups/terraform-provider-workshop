package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccOrganizationDataSource looks up the staging organization used by
// every other acceptance test.
func TestAccOrganizationDataSource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "workshop_organization" "test" {
  id = %[1]q
}
`, orgID),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.workshop_organization.test", tfjsonpath.New("id"), knownvalue.StringExact(orgID)),
				},
			},
		},
	})
}
