# Projects shared by every target. `lead` names a key of _shared/agents.hcl.
locals {
  projects = {
    provider = {
      title = "Provider"
      lead  = "builder"
    }
  }
}
