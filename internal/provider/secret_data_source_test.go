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

// TestAccSecretDataSource looks up an existing secret's metadata. Secrets
// (src/secrets/, organization+project+environment scoped) are a different
// backend module than workshop_service_variable's (src/service-variables/,
// service_id+name scoped) — this provider has no resource that creates one,
// so the test needs a secret that already exists rather than creating its
// own, the same reasoning as TestAccDomainResource's disposable domain and
// TestAccTeamMemberResource's existing org member.
func TestAccSecretDataSource(t *testing.T) {
	orgID := os.Getenv(envOrganizationID)
	projectID := os.Getenv("WORKSHOP_TEST_PROJECT_ID")
	environmentName := os.Getenv("WORKSHOP_TEST_ENVIRONMENT_NAME")
	secretName := os.Getenv("WORKSHOP_TEST_SECRET_NAME")
	if projectID == "" || environmentName == "" || secretName == "" {
		t.Skip("WORKSHOP_TEST_PROJECT_ID, WORKSHOP_TEST_ENVIRONMENT_NAME and WORKSHOP_TEST_SECRET_NAME must all be set, naming an existing secret, for this acceptance test")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "workshop_secret" "test" {
  organization_id  = %[1]q
  project_id       = %[2]q
  environment_name = %[3]q
  name             = %[4]q
}
`, orgID, projectID, environmentName, secretName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.workshop_secret.test", tfjsonpath.New("name"), knownvalue.StringExact(secretName)),
					statecheck.ExpectKnownValue("data.workshop_secret.test", tfjsonpath.New("masked_value"), knownvalue.StringExact("••••••••")),
				},
			},
		},
	})
}
