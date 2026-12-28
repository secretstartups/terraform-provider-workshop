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

// TestAccEnvironmentResource creates a project in the staging organization
// and an environment within it.
func TestAccEnvironmentResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccEnvironmentResourceConfig(orgID, "development"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_environment.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-env")),
					statecheck.ExpectKnownValue("workshop_environment.test", tfjsonpath.New("type"), knownvalue.StringExact("development")),
				},
			},
			{
				ResourceName:      "workshop_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccEnvironmentResourceConfig(orgID, "staging"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_environment.test", tfjsonpath.New("type"), knownvalue.StringExact("staging")),
				},
			},
		},
	})
}

func testAccEnvironmentResourceConfig(organizationID, envType string) string {
	return fmt.Sprintf(`
resource "workshop_project" "test" {
  organization_id = %[1]q
  name             = "tf-provider-test-env-project"
}

resource "workshop_environment" "test" {
  project_id = workshop_project.test.id
  name       = "tf-provider-test-env"
  type       = %[2]q
}
`, organizationID, envType)
}
