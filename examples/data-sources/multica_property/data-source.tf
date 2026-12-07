data "multica_property" "severity" {
  name = "Severity"
}

output "severity_id" {
  value = data.multica_property.severity.id
}
