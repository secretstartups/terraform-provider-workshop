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

// TestAccServiceResource creates a project in the staging organization and a
// service within it.
func TestAccServiceResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceResourceConfig(orgID, "web"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_service.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-service")),
					statecheck.ExpectKnownValue("workshop_service.test", tfjsonpath.New("type"), knownvalue.StringExact("web")),
					statecheck.ExpectKnownValue("workshop_service.test", tfjsonpath.New("repository_branch"), knownvalue.StringExact("main")),
					// Unset: the type-appropriate default (80 for web), confirming the
					// shorthand → deploymentConfig translation ran on create.
					statecheck.ExpectKnownValue("workshop_service.test", tfjsonpath.New("port"), knownvalue.Int64Exact(80)),
					statecheck.ExpectKnownValue("workshop_service.test", tfjsonpath.New("resource_request_cpu"), knownvalue.StringExact("100m")),
				},
			},
			{
				ResourceName:      "workshop_service.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccServiceResourceConfig(orgID, "api"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_service.test", tfjsonpath.New("type"), knownvalue.StringExact("api")),
				},
			},
			{
				// PATCH /services/:id must fold these into deploymentConfig the same
				// way POST /services does (the services.service.ts update() bug this
				// field set previously had to work around).
				Config: testAccServiceResourceConfigWithPort(orgID, "api", 9090, "/healthz"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_service.test", tfjsonpath.New("port"), knownvalue.Int64Exact(9090)),
					statecheck.ExpectKnownValue("workshop_service.test", tfjsonpath.New("health_check_path"), knownvalue.StringExact("/healthz")),
				},
			},
		},
	})
}

func testAccServiceResourceConfig(organizationID, serviceType string) string {
	return fmt.Sprintf(`
resource "workshop_project" "test" {
  organization_id = %[1]q
  name             = "tf-provider-test-service-project"
}

resource "workshop_service" "test" {
  project_id     = workshop_project.test.id
  name           = "tf-provider-test-service"
  type           = %[2]q
  repository_url = "https://github.com/secretstartups/tf-provider-test-fixture"
}
`, organizationID, serviceType)
}

func testAccServiceResourceConfigWithPort(organizationID, serviceType string, port int, healthCheckPath string) string {
	return fmt.Sprintf(`
resource "workshop_project" "test" {
  organization_id = %[1]q
  name             = "tf-provider-test-service-project"
}

resource "workshop_service" "test" {
  project_id        = workshop_project.test.id
  name              = "tf-provider-test-service"
  type              = %[2]q
  repository_url    = "https://github.com/secretstartups/tf-provider-test-fixture"
  port              = %[3]d
  health_check_path = %[4]q
}
`, organizationID, serviceType, port, healthCheckPath)
}
