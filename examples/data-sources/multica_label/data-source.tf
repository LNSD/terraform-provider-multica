data "multica_label" "bug" {
  name = "bug"
}

data "multica_label" "reviewer" {
  name          = "reviewer"
  resource_type = "agent"
}

output "label_ids" {
  value = [data.multica_label.bug.id, data.multica_label.reviewer.id]
}
