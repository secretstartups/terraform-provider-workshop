resource "workshop_service_variable" "example" {
  service_id  = workshop_service.example.id
  name        = "LOG_LEVEL"
  value       = "info"
  description = "Log verbosity"
}
