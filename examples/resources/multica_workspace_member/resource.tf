# Creating the resource emails an invitation; the person is a member once
# they accept it in Multica.
resource "multica_workspace_member" "reviewer" {
  email = "reviewer@example.com"
  role  = "admin"

  # Removing a member also disables their runtimes and archives the agents
  # on them, so guard against a destroy by mistake.
  deletion_protection = true
}

resource "multica_project" "client_portal" {
  title = "Client portal"
}

# A guest sees only the projects it is given.
resource "multica_workspace_member" "contractor" {
  email       = "contractor@example.com"
  role        = "guest"
  project_ids = [multica_project.client_portal.id]
}
