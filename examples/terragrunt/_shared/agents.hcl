# Agent definitions shared by every target.
locals {
  agents = {
    reviewer = {
      name         = "Reviewer"
      description  = "Reviews pull requests"
      instructions = "Review the pull request and report correctness bugs."
      model        = "claude-opus-5-5"
    }
    builder = {
      name         = "Builder"
      description  = "Implements issues"
      instructions = "Implement the issue and open a draft pull request."
      model        = "claude-opus-5-5"
    }
  }
}
