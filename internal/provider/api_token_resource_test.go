package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccApiTokenResource creates a personal API token. Import is
// deliberately not exercised: the secret is shown only once at creation and
// can never be recovered afterwards (see the resource's doc comment), so
// ImportStateVerify would always fail on `secret` and `expires_in_days`.
func TestAccApiTokenResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccApiTokenResourceConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("workshop_api_token.test", tfjsonpath.New("name"), knownvalue.StringExact("tf-provider-test-token")),
					statecheck.ExpectKnownValue("workshop_api_token.test", tfjsonpath.New("scopes"), knownvalue.ListExact([]knownvalue.Check{
						knownvalue.StringExact("projects.view"),
					})),
				},
			},
		},
	})
}

func testAccApiTokenResourceConfig() string {
	return `
resource "workshop_api_token" "test" {
  name            = "tf-provider-test-token"
  scopes          = ["projects.view"]
  expires_in_days = 1
}
`
}
