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

// TestAccTeamResource creates and updates a team in the staging organization.
func TestAccTeamResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccTeamResourceConfig(orgID, "tf-provider-test-team"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_team.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-team")),
				},
			},
			{
				ResourceName: "workshop_team.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					res, ok := s.RootModule().Resources["workshop_team.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return res.Primary.Attributes["organization_id"] + "/" + res.Primary.Attributes["id"], nil
				},
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Team names are globally unique (not just within the org) — give
				// the renamed team a fresh, still-unique name.
				Config: testAccTeamResourceConfig(orgID, "tf-provider-test-team-renamed"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_team.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-team-renamed")),
				},
			},
		},
	})
}

func testAccTeamResourceConfig(organizationID, name string) string {
	return fmt.Sprintf(`
resource "workshop_team" "test" {
  organization_id = %[1]q
  name            = %[2]q
}
`, organizationID, name)
}
