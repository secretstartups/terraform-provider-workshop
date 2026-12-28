# Adds an existing organization member to a team directly. This models only
# the direct-add flow (POST .../members); it does not cover inviting someone
# by email who isn't an organization member yet (a separate, async
# invitation flow with its own pending/accepted/declined lifecycle).
resource "workshop_team_member" "example" {
  organization_id   = workshop_organization.example.id
  team_id           = workshop_team.platform.id
  user_id           = "00000000-0000-0000-0000-000000000002"
  role_id           = workshop_role.example.id
  inherits_org_role = false
}
