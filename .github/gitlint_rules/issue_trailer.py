"""gitlint rule requiring the Multica issue a commit belongs to, as a `Closes:` or `Link:` trailer.

Work is tracked in Multica, not GitHub issues, so the trailer is the only link from a commit back to the issue
that explains why it exists. The keys follow the Linux kernel's: `Closes:` when the commit finishes the issue,
`Link:` when it is only part of it. Unlike the kernel, the value is the issue key (`GAIA-16`), not a URL.
"""

import re

from gitlint.git import GitCommit
from gitlint.rules import CommitRule, RuleViolation

ISSUE_TRAILER: re.Pattern[str] = re.compile(r'^(Closes|Link): GAIA-\d+$')


class IssueTrailer(CommitRule):
    """Reject a commit without a `Closes: GAIA-<n>` or `Link: GAIA-<n>` trailer."""

    name = 'issue-trailer'
    id = 'UC4'

    def validate(self, commit: GitCommit) -> list[RuleViolation]:
        """Report a body with no line matching the issue trailer."""
        for line in commit.message.body:
            if ISSUE_TRAILER.match(line):
                return []
        message = "Body has no 'Closes: GAIA-<n>' or 'Link: GAIA-<n>' trailer naming the Multica issue"
        return [RuleViolation(self.id, message)]
