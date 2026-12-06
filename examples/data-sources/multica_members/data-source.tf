data "multica_members" "admins" {
  role = "admin"
}

output "admin_emails" {
  value = data.multica_members.admins.members[*].email
}
