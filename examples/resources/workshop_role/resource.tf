# Every role reachable through the Workshop API is a plain, mutable custom
# role (is_system_role is always false in practice) — this is a full CRUD
# resource, not a read-only data source. See the resource's doc comment for
# why. Deleting a role that is still assigned to a member is rejected by the
# API, so `terraform destroy` fails loudly rather than leaving it orphaned.
resource "workshop_role" "deployer" {
  organization_id = workshop_organization.example.id
  name            = "deployer"
  description     = "Can view and deploy services, but not manage billing or members"
  permissions     = ["projects.view", "services.view", "services.deploy"]
}
