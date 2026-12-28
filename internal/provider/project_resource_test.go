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

// TestAccProjectResource exercises a project inside the staging
// organization named by WORKSHOP_ORGANIZATION_ID (see testAccPreCheck):
// projects are intentionally not created inside a throwaway organization
// made by this same test run, since organization creation's semantics are
// still an open question (see organization_resource_test.go).
func TestAccProjectResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProjectResourceConfig(orgID, "tf-provider-test-project", "A test project"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_project.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-project")),
					statecheck.ExpectKnownValue("workshop_project.test", tfjsonpath.New("organization_id"), knownvalue.StringExact(orgID)),
				},
			},
			{
				ResourceName:      "workshop_project.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccProjectResourceConfig(orgID, "tf-provider-test-project-renamed", "An updated test project"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_project.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-project-renamed")),
					statecheck.ExpectKnownValue("workshop_project.test", tfjsonpath.New("description"), knownvalue.StringExact("An updated test project")),
				},
			},
		},
	})
}

func testAccProjectResourceConfig(organizationID, name, description string) string {
	return fmt.Sprintf(`
resource "workshop_project" "test" {
  organization_id = %[1]q
  name             = %[2]q
  description      = %[3]q
}
`, organizationID, name, description)
}
