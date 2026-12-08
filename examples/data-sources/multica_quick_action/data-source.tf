data "multica_quick_action" "review" {
  name = "Review"
}

output "review_quick_action_id" {
  value = data.multica_quick_action.review.id
}
