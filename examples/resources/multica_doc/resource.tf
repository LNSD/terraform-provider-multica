resource "multica_doc_folder" "process" {
  title = "Process"
}

resource "multica_doc" "goals" {
  title     = "Project goals"
  content   = file("${path.module}/docs/goals.md")
  folder_id = multica_doc_folder.process.id
}
