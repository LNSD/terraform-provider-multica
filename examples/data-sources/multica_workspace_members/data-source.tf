data "multica_workspace_members" "admins" {
  role = "admin"
}

output "admin_emails" {
  value = data.multica_workspace_members.admins.members[*].email
}
