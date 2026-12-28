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

// TestAccProjectDataSource creates a throwaway project, then looks it up by
// ID through the data source.
func TestAccProjectDataSource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "workshop_project" "test" {
  organization_id = %[1]q
  name             = "tf-provider-test-project-ds"
}

data "workshop_project" "test" {
  id = workshop_project.test.id
}
`, orgID),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.workshop_project.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-project-ds")),
					statecheck.ExpectKnownValue("data.workshop_project.test", tfjsonpath.New("organization_id"), knownvalue.StringExact(orgID)),
				},
			},
		},
	})
}
