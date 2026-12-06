resource "multica_doc_folder" "process" {
  title = "Process"
}

resource "multica_doc_folder" "onboarding" {
  title     = "Onboarding"
  parent_id = multica_doc_folder.process.id
}
