#!/usr/bin/env bash
# Prints, as a JSON array, the Multica releases the client must be checked
# against, following the support policy in AGENTS.md: every published
# release of the three newest release lines up to
# internal/client/UPSTREAM_VERSION.
#
# A release line is the major version, or the minor version while Multica is
# below 1.0 (where a minor release may break the API, as semver allows).
# For example, with UPSTREAM_VERSION v0.14.1 the lines are 0.12, 0.13 and
# 0.14, and the releases are v0.12.0 ... v0.14.1.
#
# Fails when internal/client/MINIMUM_SERVER_VERSION is not the first release
# of the oldest supported line, so the Go version check stays in step.
#
# With --latest, also adds the newest Multica release, so CI can spot an
# upstream change the client does not support yet.
#
# Needs the GitHub CLI (gh) and jq.
set -euo pipefail

supported_lines=3

repo_root="$(cd "$(dirname "$0")/.." && pwd)"
minimum="$(tr -d '[:space:]' < "$repo_root/internal/client/MINIMUM_SERVER_VERSION")"
pinned="$(tr -d '[:space:]' < "$repo_root/internal/client/UPSTREAM_VERSION")"

# Published releases, oldest first. Drafts and pre-releases are skipped.
releases="$(gh release list --repo multica-ai/multica --limit 1000 \
  --exclude-drafts --exclude-pre-releases --json tagName --jq '.[].tagName' \
  | sort -V)"

# True when $1 <= $2 in version order.
version_at_most() {
  [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -n 1)" = "$1" ]
}

# release_line v0.14.1 -> 0.14 ; release_line v2.3.0 -> 2
release_line() {
  local major minor
  IFS=. read -r major minor _ <<< "${1#v}"
  if [ "$major" = "0" ]; then
    echo "0.$minor"
  else
    echo "$major"
  fi
}

# Releases up to the pinned one.
up_to_pinned=()
for release in $releases; do
  if version_at_most "$release" "$pinned"; then
    up_to_pinned+=("$release")
  fi
done

# The newest $supported_lines release lines among them.
lines="$(for release in "${up_to_pinned[@]}"; do release_line "$release"; done \
  | sort -V -u | tail -n "$supported_lines")"

selected=()
for release in "${up_to_pinned[@]}"; do
  if grep -qx "$(release_line "$release")" <<< "$lines"; then
    selected+=("$release")
  fi
done

if [ "${#selected[@]}" -eq 0 ]; then
  echo "no Multica release up to $pinned" >&2
  exit 1
fi

if [ "${selected[0]}" != "$minimum" ]; then
  echo "internal/client/MINIMUM_SERVER_VERSION is $minimum, but the support policy" >&2
  echo "starts at ${selected[0]}. Update the file." >&2
  exit 1
fi

if [ "${1:-}" = "--latest" ]; then
  latest="$(printf '%s\n' "$releases" | tail -n 1)"
  if ! version_at_most "$latest" "$pinned"; then
    selected+=("$latest")
  fi
fi

printf '%s\n' "${selected[@]}" | jq --raw-input --slurp --compact-output 'split("\n") | map(select(. != ""))'
