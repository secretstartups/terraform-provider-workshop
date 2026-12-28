package provider

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccRoleResource creates, imports, and updates a custom role in the
// staging organization.
func TestAccRoleResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccRoleResourceConfig(orgID, "tf-provider-test-role", []string{"projects.view"}),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_role.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-role")),
					statecheck.ExpectKnownValue("workshop_role.test", tfjsonpath.New("permissions"), knownvalue.ListExact([]knownvalue.Check{
						knownvalue.StringExact("projects.view"),
					})),
					statecheck.ExpectKnownValue("workshop_role.test", tfjsonpath.New("is_system_role"), knownvalue.Bool(false)),
				},
			},
			{
				ResourceName: "workshop_role.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					res, ok := s.RootModule().Resources["workshop_role.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return res.Primary.Attributes["organization_id"] + "/" + res.Primary.Attributes["id"], nil
				},
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccRoleResourceConfig(orgID, "tf-provider-test-role-renamed", []string{"projects.view", "projects.edit"}),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_role.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-role-renamed")),
					statecheck.ExpectKnownValue("workshop_role.test", tfjsonpath.New("permissions"), knownvalue.ListExact([]knownvalue.Check{
						knownvalue.StringExact("projects.view"),
						knownvalue.StringExact("projects.edit"),
					})),
				},
			},
		},
	})
}

func testAccRoleResourceConfig(organizationID, name string, permissions []string) string {
	quoted := make([]string, len(permissions))
	for i, p := range permissions {
		quoted[i] = fmt.Sprintf("%q", p)
	}
	permList := "[" + strings.Join(quoted, ", ") + "]"

	return fmt.Sprintf(`
resource "workshop_role" "test" {
  organization_id = %[1]q
  name            = %[2]q
  permissions     = %[3]s
}
`, organizationID, name, permList)
}
