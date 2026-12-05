"""gitlint rule holding a title's scope to the list in the commit skill.

The scopes name this repository's packages and areas, so `git log` can be filtered by them. A scope outside the
list is usually a file name or a typo, and either way it splits one area's history across two names. Keep
`SCOPES` in step with the Scope Rules table in `.agents/skills/commit/SKILL.md`.
"""

import re

from gitlint.git import GitCommit
from gitlint.rules import CommitRule, RuleViolation

SCOPES: frozenset[str] = frozenset({
    # Go packages
    'provider',
    'client',
    'resources',
    'datasources',
    # Non-code areas
    'docs',
    'code',
    'meta',
    'examples',
    'skills',
    'agents',
    'nix',
    'justfile',
    'ci',
    'release',
    'deps',
})

# `type(scope): ...` or `type(scope)!: ...`; a title without a scope has nothing to check.
TITLE_SCOPE: re.Pattern[str] = re.compile(r'^[a-z]+\(([^)]*)\)!?: ')


class TitleScope(CommitRule):
    """Reject a title whose scope is not one of the repository's scopes."""

    name = 'title-scope'
    id = 'UC3'

    def validate(self, commit: GitCommit) -> list[RuleViolation]:
        """Report a scope missing from `SCOPES`."""
        title = commit.message.title
        match = TITLE_SCOPE.match(title)
        if match is None:
            return []
        scope = match.group(1)
        if scope in SCOPES:
            return []
        allowed = ', '.join(sorted(SCOPES))
        message = f"Title scope '{scope}' is not one of: {allowed}"
        return [RuleViolation(self.id, message, title, 1)]
