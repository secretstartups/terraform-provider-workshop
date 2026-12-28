resource "workshop_project" "example" {
  organization_id = workshop_organization.example.id
  name            = "my-web-app"
  description     = "A full-stack web application"
}
