package provider

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccClusterResource registers a VPN-only cluster (method = "private")
// in the staging organization. Chosen over method = "local" for this test
// because it needs no certificate material — register-private stores no
// endpoint or credentials at all, and (like register-local) does no
// reachability check before marking the row "running", so this is a safe,
// side-effect-free way to exercise the full create/import/update cycle.
func TestAccClusterResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccClusterResourceConfig(orgID, "tf-provider-test-cluster"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_cluster.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-cluster")),
					statecheck.ExpectKnownValue("workshop_cluster.test", tfjsonpath.New("method"), knownvalue.StringExact("private")),
					statecheck.ExpectKnownValue("workshop_cluster.test", tfjsonpath.New("status"), knownvalue.StringExact("running")),
					statecheck.ExpectKnownValue("workshop_cluster.test", tfjsonpath.New("cluster_lifecycle"), knownvalue.StringExact("persistent")),
				},
			},
			{
				ResourceName: "workshop_cluster.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					res, ok := s.RootModule().Resources["workshop_cluster.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return res.Primary.Attributes["organization_id"] + "/" + res.Primary.Attributes["id"], nil
				},
				ImportState: true,
				// method is input-only for "private" (never returned) — ignore it.
				ImportStateVerifyIgnore: []string{"method"},
				ImportStateVerify:       true,
			},
			{
				Config: testAccClusterResourceUpdatedConfig(orgID, "tf-provider-test-cluster-renamed"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_cluster.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-cluster-renamed")),
					statecheck.ExpectKnownValue("workshop_cluster.test", tfjsonpath.New("cluster_lifecycle"), knownvalue.StringExact("ephemeral")),
					statecheck.ExpectKnownValue("workshop_cluster.test", tfjsonpath.New("tags"), knownvalue.MapExact(map[string]knownvalue.Check{
						"env": knownvalue.StringExact("test"),
					})),
				},
			},
		},
	})
}

func testAccClusterResourceConfig(organizationID, name string) string {
	return fmt.Sprintf(`
resource "workshop_cluster" "test" {
  organization_id = %[1]q
  method           = "private"
  name             = %[2]q
}
`, organizationID, name)
}

func testAccClusterResourceUpdatedConfig(organizationID, name string) string {
	deletionAt := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	return fmt.Sprintf(`
resource "workshop_cluster" "test" {
  organization_id       = %[1]q
  method                = "private"
  name                  = %[2]q
  cluster_lifecycle     = "ephemeral"
  scheduled_deletion_at = %[3]q
  tags = {
    env = "test"
  }
}
`, organizationID, name, deletionAt)
}
