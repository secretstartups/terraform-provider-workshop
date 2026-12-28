package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccOrganizationResource creates a real organization in the staging
// Workshop deployment. Whether POST /organizations is meant for general
// self-service (vs. an admin/internal-only path) is still open — see the
// "Open items" section of the provider README — so this test, like the
// resource itself, may need to change once that's settled.
func TestAccOrganizationResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccOrganizationResourceConfig("tf-provider-test-org", "A test organization"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_organization.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-org")),
					statecheck.ExpectKnownValue("workshop_organization.test", tfjsonpath.New("description"), knownvalue.StringExact("A test organization")),
				},
			},
			{
				ResourceName:      "workshop_organization.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccOrganizationResourceConfig("tf-provider-test-org-renamed", "An updated test organization"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_organization.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-org-renamed")),
					statecheck.ExpectKnownValue("workshop_organization.test", tfjsonpath.New("description"), knownvalue.StringExact("An updated test organization")),
				},
			},
		},
	})
}

func testAccOrganizationResourceConfig(name, description string) string {
	return fmt.Sprintf(`
resource "workshop_organization" "test" {
  name        = %[1]q
  description = %[2]q
}
`, name, description)
}
