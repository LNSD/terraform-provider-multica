data "multica_issue_status" "human_review" {
  name = "Human review"
}

output "human_review_key" {
  value = data.multica_issue_status.human_review.key
}
