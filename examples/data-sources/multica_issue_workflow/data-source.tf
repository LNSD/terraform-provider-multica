data "multica_issue_workflow" "delivery" {
  name = "Delivery"
}

resource "multica_project" "provider" {
  title       = "Provider"
  workflow_id = data.multica_issue_workflow.delivery.id
}
