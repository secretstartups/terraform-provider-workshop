terraform {
  required_providers {
    workshop = {
      source = "secretstartups/workshop"
    }
  }
}

# Configuration can come from these attributes, or from the
# WORKSHOP_API_URL / WORKSHOP_API_TOKEN / WORKSHOP_ORGANIZATION_ID
# environment variables.
provider "workshop" {
  endpoint        = "https://api.workshop.example.com"
  organization_id = "00000000-0000-0000-0000-000000000000"
}
