resource "multica_property" "severity" {
  name        = "Severity"
  type        = "select"
  description = "How badly the issue hurts users."
  icon        = "flag"

  options = [
    { name = "Low", color = "#22c55e" },
    { name = "High", color = "#ef4444" },
  ]
}

resource "multica_property" "customer" {
  name = "Customer"
  type = "text"
}
