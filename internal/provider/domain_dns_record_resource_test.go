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

// TestAccDomainDnsRecordResource adds a DNS record to an already-active
// (verified) domain. DNS can only be managed once a domain is `active`
// (domains.service.ts's dnsOf() refuses otherwise), and nothing in this
// provider can get a connected domain to `active` without a real DNS
// publish + domains/:id/verify round trip, so this test takes an existing
// active domain's id rather than provisioning one itself.
func TestAccDomainDnsRecordResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)
	domainID := os.Getenv("WORKSHOP_TEST_ACTIVE_DOMAIN_ID")
	if domainID == "" {
		t.Skip("WORKSHOP_TEST_ACTIVE_DOMAIN_ID must be set to an existing active domain's ID for this acceptance test")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccDomainDnsRecordResourceConfig(orgID, domainID, "203.0.113.10"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_domain_dns_record.test", tfjsonpath.New("type"), knownvalue.StringExact("A")),
					statecheck.ExpectKnownValue("workshop_domain_dns_record.test", tfjsonpath.New("value"), knownvalue.StringExact("203.0.113.10")),
					statecheck.ExpectKnownValue("workshop_domain_dns_record.test", tfjsonpath.New("ttl"), knownvalue.Int64Exact(300)),
				},
			},
			{
				ResourceName: "workshop_domain_dns_record.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					res, ok := s.RootModule().Resources["workshop_domain_dns_record.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return res.Primary.Attributes["organization_id"] + "/" + res.Primary.Attributes["domain_id"] + "/" + res.Primary.Attributes["id"], nil
				},
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDomainDnsRecordResourceConfig(orgID, domainID, "203.0.113.20"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_domain_dns_record.test", tfjsonpath.New("value"), knownvalue.StringExact("203.0.113.20")),
				},
			},
		},
	})
}

func testAccDomainDnsRecordResourceConfig(organizationID, domainID, value string) string {
	return fmt.Sprintf(`
resource "workshop_domain_dns_record" "test" {
  organization_id = %[1]q
  domain_id       = %[2]q
  type            = "A"
  host            = "tf-provider-test"
  value           = %[3]q
}
`, organizationID, domainID, value)
}
