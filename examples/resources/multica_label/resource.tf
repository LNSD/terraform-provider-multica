resource "multica_label" "bug" {
  name        = "bug"
  description = "Something is broken."
  color       = "#ef4444"
}

resource "multica_label" "reviewer" {
  resource_type = "agent"
  name          = "reviewer"
  color         = "#3b82f6"
}
