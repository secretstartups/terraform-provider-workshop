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

// TestAccTeamMemberResource adds an existing organization member to a team.
// Requires WORKSHOP_TEST_USER_ID: the user id of an existing member of the
// staging organization (not the invite flow — see the resource's doc
// comment — so a fresh test user can't just be created inline).
func TestAccTeamMemberResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)
	userID := os.Getenv("WORKSHOP_TEST_USER_ID")
	if userID == "" {
		t.Skip("WORKSHOP_TEST_USER_ID must be set to an existing organization member's user id for this acceptance test")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccTeamMemberResourceConfig(orgID, userID, false),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_team_member.test", tfjsonpath.New("user_id"), knownvalue.StringExact(userID)),
					statecheck.ExpectKnownValue("workshop_team_member.test", tfjsonpath.New("inherits_org_role"), knownvalue.Bool(false)),
				},
			},
			{
				ResourceName: "workshop_team_member.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					res, ok := s.RootModule().Resources["workshop_team_member.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return res.Primary.Attributes["organization_id"] + "/" + res.Primary.Attributes["team_id"] + "/" + res.Primary.Attributes["id"], nil
				},
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccTeamMemberResourceConfig(orgID, userID, true),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_team_member.test", tfjsonpath.New("inherits_org_role"), knownvalue.Bool(true)),
				},
			},
		},
	})
}

func testAccTeamMemberResourceConfig(organizationID, userID string, inheritsOrgRole bool) string {
	return fmt.Sprintf(`
resource "workshop_team" "test" {
  organization_id = %[1]q
  name            = "tf-provider-test-team-member-team"
}

resource "workshop_team_member" "test" {
  organization_id    = %[1]q
  team_id            = workshop_team.test.id
  user_id            = %[2]q
  inherits_org_role  = %[3]t
}
`, organizationID, userID, inheritsOrgRole)
}
