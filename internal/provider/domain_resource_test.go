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

// TestAccDomainResource connects a domain (source = "connect") in the
// staging organization. Deliberately never exercises source = "register":
// that purchases a real domain through a real registrar (Namecheap, or the
// organization's own Cloudflare account) and may not be refundable — see
// the provider README's Open Items. Run only against a domain name this
// staging organization does not need to keep; connecting leaves it
// `pending_verification` (never actually verified, since nothing publishes
// the TXT record), which is fine for this test's purposes.
func TestAccDomainResource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)
	domainName := os.Getenv("WORKSHOP_TEST_DOMAIN")
	if domainName == "" {
		t.Skip("WORKSHOP_TEST_DOMAIN must be set to a disposable domain name for this acceptance test")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccDomainResourceConfig(orgID, domainName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_domain.test", tfjsonpath.New("name"), knownvalue.StringExact(domainName)),
					statecheck.ExpectKnownValue("workshop_domain.test", tfjsonpath.New("source"), knownvalue.StringExact("connect")),
					statecheck.ExpectKnownValue("workshop_domain.test", tfjsonpath.New("type"), knownvalue.StringExact("connected")),
				},
			},
			{
				ResourceName: "workshop_domain.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					res, ok := s.RootModule().Resources["workshop_domain.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return res.Primary.Attributes["organization_id"] + "/" + res.Primary.Attributes["id"], nil
				},
				ImportState: true,
				// source/provider/confirm/years/registrant fields are input-only
				// for "connect" (never sent, never returned) — ignore them.
				ImportStateVerifyIgnore: []string{"source", "provider", "confirm", "years", "zone_id", "integration_id"},
				ImportStateVerify:       true,
			},
		},
	})
}

func testAccDomainResourceConfig(organizationID, domainName string) string {
	return fmt.Sprintf(`
resource "workshop_domain" "test" {
  organization_id = %[1]q
  name            = %[2]q
  source          = "connect"
}
`, organizationID, domainName)
}
