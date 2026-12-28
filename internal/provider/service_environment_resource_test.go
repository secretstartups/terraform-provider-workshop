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

// TestAccServiceEnvironmentResource creates a project, an environment and a
// service in the staging organization, then attaches the service to the
// environment.
func TestAccServiceEnvironmentResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceEnvironmentResourceConfig(orgID, false),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_service_environment.test", tfjsonpath.New("auto_deploy_on_push"), knownvalue.Bool(false)),
				},
			},
			{
				ResourceName: "workshop_service_environment.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					// Composite import id: <service_id>/<environment_id>.
					res, ok := s.RootModule().Resources["workshop_service_environment.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return res.Primary.Attributes["service_id"] + "/" + res.Primary.Attributes["environment_id"], nil
				},
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccServiceEnvironmentResourceConfig(orgID, true),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_service_environment.test", tfjsonpath.New("auto_deploy_on_push"), knownvalue.Bool(true)),
				},
			},
		},
	})
}

func testAccServiceEnvironmentResourceConfig(organizationID string, autoDeploy bool) string {
	return fmt.Sprintf(`
resource "workshop_project" "test" {
  organization_id = %[1]q
  name             = "tf-provider-test-svcenv-project"
}

resource "workshop_environment" "test" {
  project_id = workshop_project.test.id
  name       = "tf-provider-test-svcenv-env"
  type       = "development"
}

resource "workshop_service" "test" {
  project_id     = workshop_project.test.id
  name           = "tf-provider-test-svcenv-service"
  type           = "web"
  repository_url = "https://github.com/secretstartups/tf-provider-test-fixture"
}

resource "workshop_service_environment" "test" {
  service_id          = workshop_service.test.id
  environment_id      = workshop_environment.test.id
  auto_deploy_on_push = %[2]t
}
`, organizationID, autoDeploy)
}
