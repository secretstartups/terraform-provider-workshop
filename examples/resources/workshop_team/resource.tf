# Team names are globally unique across the whole Workshop instance, not
# just within the organization — pick a name that won't collide.
resource "workshop_team" "platform" {
  organization_id = workshop_organization.example.id
  name            = "platform"
  description     = "Owns shared infrastructure and tooling"
}
