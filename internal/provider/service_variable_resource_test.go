package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccServiceVariableResource creates a service and sets one of its
// default variables.
func TestAccServiceVariableResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceVariableResourceConfig(orgID, "first-value"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_service_variable.test", tfjsonpath.New("name"), knownvalue.StringExact("LOG_LEVEL")),
					statecheck.ExpectKnownValue("workshop_service_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("first-value")),
				},
			},
			{
				ResourceName: "workshop_service_variable.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					res, ok := s.RootModule().Resources["workshop_service_variable.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return res.Primary.Attributes["service_id"] + "/" + res.Primary.Attributes["name"], nil
				},
				ImportState: true,
				// description is write-only (not returned by the API), so a
				// post-import state comparison on it would always differ.
				ImportStateVerifyIgnore: []string{"description"},
				ImportStateVerify:       true,
			},
			{
				Config: testAccServiceVariableResourceConfig(orgID, "second-value"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_service_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("second-value")),
				},
			},
		},
	})
}

func testAccServiceVariableResourceConfig(organizationID, value string) string {
	return fmt.Sprintf(`
resource "workshop_project" "test" {
  organization_id = %[1]q
  name             = "tf-provider-test-svcvar-project"
}

resource "workshop_service" "test" {
  project_id     = workshop_project.test.id
  name           = "tf-provider-test-svcvar-service"
  type           = "web"
  repository_url = "https://github.com/secretstartups/tf-provider-test-fixture"
}

resource "workshop_service_variable" "test" {
  service_id  = workshop_service.test.id
  name        = "LOG_LEVEL"
  value       = %[2]q
  description = "Log verbosity"
}
`, organizationID, value)
}
