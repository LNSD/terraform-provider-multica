# Display available commands and their descriptions (default target)
default:
    @just --list


## Build and test

# Build every package (go build)
[group: 'build']
go-build *EXTRA_FLAGS:
    go build ./... {{EXTRA_FLAGS}}

# Install the provider binary into GOBIN (go install)
[group: 'build']
go-install:
    go install .

# Run the unit tests (go test)
[group: 'test']
test-unit *EXTRA_FLAGS:
    go test ./... {{EXTRA_FLAGS}}

# Run the acceptance tests; needs a running Multica server and MULTICA_* variables set
[group: 'test']
test-acceptance *EXTRA_FLAGS:
    TF_ACC=1 go test ./... -v -timeout 120m {{EXTRA_FLAGS}}

# Prepare a fresh Multica server for the acceptance tests and print the MULTICA_*
# variables they read as KEY=VALUE lines. The server must run with APP_ENV=test
# and MULTICA_DEV_VERIFICATION_CODE=888888, so sign-in needs no email. The runtime
# is registered the way a daemon registers one; no daemon runs, so the tests can
# create agents on it but never execute a task. Needs curl and jq.
[group: 'test']
test-acceptance-workspace SERVER_URL:
    #!/usr/bin/env bash
    set -euo pipefail
    server="{{SERVER_URL}}"
    email="acceptance@example.com"

    # post PATH JSON [TOKEN] sends a JSON body and prints the JSON response.
    # On an HTTP error it names the failing endpoint on stderr, since curl's own
    # message only gives the status.
    post() {
      local auth=()
      if [ $# -ge 3 ]; then
        auth=(-H "Authorization: Bearer $3")
      fi
      curl -sS --fail-with-body -X POST "$server$1" \
        -H 'Content-Type: application/json' "${auth[@]}" -d "$2" || {
        echo "POST $1 failed" >&2
        return 1
      }
    }

    post /auth/send-code "{\"email\":\"$email\"}" > /dev/null
    session="$(post /auth/verify-code "{\"email\":\"$email\",\"code\":\"888888\"}" | jq -r .token)"
    workspace="$(post /api/workspaces '{"name":"Acceptance","slug":"acceptance"}' "$session" | jq -r .id)"
    token="$(post /api/tokens '{"name":"acceptance"}' "$session" | jq -r .token)"
    runtime="$(post /api/daemon/register "{
      \"workspace_id\": \"$workspace\",
      \"daemon_id\": \"acceptance\",
      \"device_name\": \"acceptance\",
      \"runtimes\": [{\"name\": \"acceptance\", \"type\": \"claude\", \"version\": \"0\", \"status\": \"online\"}]
    }" "$token" | jq -r '.runtimes[0].id')"

    echo "MULTICA_SERVER_URL=$server"
    echo "MULTICA_TOKEN=$token"
    echo "MULTICA_WORKSPACE=$workspace"
    echo "MULTICA_TEST_RUNTIME_ID=$runtime"
    echo "MULTICA_TEST_MEMBER_EMAIL=$email"

# Start a disposable Multica server that belongs to this run alone, on a free local
# port that Docker picks, and prepare it with test-acceptance-workspace. Prints the
# same KEY=VALUE lines plus MULTICA_TEST_SERVER_RUN, the name to pass to
# test-acceptance-server-stop. VERSION is a Multica release, by default the one in
# internal/client/UPSTREAM_VERSION. A failed start removes what it created. Needs
# Docker, curl, jq and openssl.
[doc('Start a disposable Multica server that belongs to this run alone')]
[group: 'test']
test-acceptance-server-start VERSION="":
    #!/usr/bin/env bash
    set -euo pipefail
    version="{{VERSION}}"
    if [ -z "$version" ]; then
      version="$(tr -d '[:space:]' < internal/client/UPSTREAM_VERSION)"
    fi
    run="multica-acceptance-$(openssl rand -hex 6)"
    label="multica-acceptance-run=$run"
    echo "Starting $run (Multica $version)" >&2
    trap 'just test-acceptance-server-stop "$run"' EXIT

    docker network create --label "$label" "$run" > /dev/null
    # Named, so that the database storage can be traced to this run.
    docker volume create --label "$label" "$run" > /dev/null
    docker run -d --name "$run-postgres" --label "$label" \
      --network "$run" --network-alias postgres \
      -v "$run:/var/lib/postgresql/data" \
      -e POSTGRES_DB=multica -e POSTGRES_USER=multica -e POSTGRES_PASSWORD=multica \
      pgvector/pgvector:pg17 > /dev/null
    # APP_ENV=test enables the fixed verification code used to sign in.
    # The Composio flag lets the server store an agent's toolkit allow-list.
    # The Multica 1.0 flag lets it store a project's Lead Agent and check-in.
    docker run -d --name "$run-backend" --label "$label" \
      --network "$run" -p 127.0.0.1::8080 \
      -e DATABASE_URL='postgres://multica:multica@postgres:5432/multica?sslmode=disable' \
      -e JWT_SECRET="$(openssl rand -hex 32)" \
      -e APP_ENV=test \
      -e MULTICA_DEV_VERIFICATION_CODE=888888 \
      -e FF_COMPOSIO_MCP_APPS=true \
      -e FF_MULTICA_V1=true \
      "ghcr.io/multica-ai/multica-backend:$version" > /dev/null
    server="http://$(docker port "$run-backend" 8080/tcp)"

    ready=
    for _ in $(seq 60); do
      if curl -sf --max-time 5 "$server/healthz" > /dev/null; then ready=1; fi
      # Checked after the request: a stopped container frees its port, so another
      # server could have answered. just reads four opening braces as two.
      if [ "$(docker inspect -f '{{{{.State.Running}}' "$run-backend")" != true ]; then
        ready=
        break
      fi
      if [ -n "$ready" ]; then break; fi
      sleep 2
    done
    if [ -z "$ready" ]; then
      docker logs "$run-backend" >&2
      echo "$run did not become ready" >&2
      exit 1
    fi

    variables="$(just test-acceptance-workspace "$server")"
    trap - EXIT
    echo "$variables"
    echo "MULTICA_TEST_SERVER_RUN=$run"

# Remove one server's containers, network and database volume, and nothing else.
# RUN is the MULTICA_TEST_SERVER_RUN that test-acceptance-server-start printed.
[doc("Remove one server's containers, network and database volume, and nothing else")]
[group: 'test']
test-acceptance-server-stop RUN:
    #!/usr/bin/env bash
    set -euo pipefail
    run="{{RUN}}"
    if ! [[ "$run" =~ ^multica-acceptance-[0-9a-f]{12}$ ]]; then
      echo "Not a MULTICA_TEST_SERVER_RUN value: '$run'" >&2
      exit 1
    fi
    filter="label=multica-acceptance-run=$run"
    docker ps -aq --filter "$filter" | xargs -r docker rm -f -v > /dev/null
    docker network ls -q --filter "$filter" | xargs -r docker network rm > /dev/null
    docker volume ls -q --filter "$filter" | xargs -r docker volume rm > /dev/null
    echo "Removed $run" >&2

# Run the e2e suite (e2e/): Testcontainers starts a disposable Multica server and
# the tests check its state through the upstream `multica` CLI. Needs Docker. The
# CLI release matching internal/client/UPSTREAM_VERSION is downloaded once into
# .cache/, checked against the release's checksums. Needs curl and sha256sum.
[group: 'test']
test-e2e *EXTRA_FLAGS:
    #!/usr/bin/env bash
    set -euo pipefail
    version="$(tr -d '[:space:]' < internal/client/UPSTREAM_VERSION)"
    os="$(uname -s | tr '[:upper:]' '[:lower:]')"
    case "$(uname -m)" in
      x86_64) arch=amd64 ;;
      aarch64 | arm64) arch=arm64 ;;
      *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
    esac
    dir=".cache/multica-cli/$version-$os-$arch"
    if [ ! -x "$dir/multica" ]; then
      archive="multica-cli-${version#v}-$os-$arch.tar.gz"
      base="https://github.com/multica-ai/multica/releases/download/$version"
      mkdir -p "$dir"
      curl -sSfL -o "$dir/$archive" "$base/$archive"
      curl -sSfL -o "$dir/checksums.txt" "$base/checksums.txt"
      (cd "$dir" && grep " $archive\$" checksums.txt | sha256sum -c -)
      tar -xzf "$dir/$archive" -C "$dir" multica
      rm "$dir/$archive" "$dir/checksums.txt"
    fi
    MULTICA_E2E_CLI="$PWD/$dir/multica" go test -tags e2e ./e2e/... -v -count=1 -timeout 30m {{EXTRA_FLAGS}}

# Regenerate the Registry docs (go generate)
[group: 'build']
go-generate:
    go generate ./...


## Code formatting and linting


# Format Go code and group imports (golangci-lint formatters: gofmt -s, gci)
[group: 'format']
go-fmt:
    @echo "✨ Formatting code..."
    golangci-lint fmt ./...


# Check formatting without writing, printing what `just go-fmt` would change
[group: 'format']
go-fmt-check:
    @echo "✨ Checking formatting..."
    golangci-lint fmt --diff ./...

# Lint Go code, formatting and import grouping included (golangci-lint, .golangci.yml)
[group: 'check']
lint:
    #!/usr/bin/env bash
    set -e # Exit on error
    echo "🔎 Linting code..."
    golangci-lint run ./...
    # See docs/code/tests-functions.md §2.
    go run ./tools/testphases .

# Vet Go code (go vet)
[group: 'check']
go-vet:
    @echo "🔍 Vetting code..."
    go vet ./...

# Check the agent-facing docs and the agent skills (lorecraft)
[group: 'check']
docs-check:
    lorecraft check


# Fail on a breaking schema difference from a commit, by default the last release
# (docs/code/tf-breaking-changes.md). Builds both providers and reads their
# schemas with OpenTofu; the comparison is .github/schema-breaking.jq.
[group: 'check']
schema-breaking-check BASE="":
    #!/usr/bin/env bash
    set -euo pipefail
    base="{{BASE}}"
    if [ -z "$base" ]; then
        base="$(git describe --tags --abbrev=0 --match 'v[0-9]*' HEAD)"
    fi
    echo "🔬 Comparing the provider schema with $base..."
    work="$(mktemp -d)"
    trap 'git worktree remove --force "$work/base-src" 2>/dev/null; rm -rf "$work"' EXIT

    git worktree add --quiet --detach "$work/base-src" "$base"
    (cd "$work/base-src" && go build -o "$work/base-bin/terraform-provider-multica" .)
    go build -o "$work/head-bin/terraform-provider-multica" .

    # An empty configuration that requires the provider, read once per build
    # through a dev override, so nothing is downloaded and no init is needed.
    mkdir "$work/config"
    cat > "$work/config/main.tf" <<EOF
    terraform {
      required_providers {
        multica = { source = "LNSD/multica" }
      }
    }
    EOF
    for build in base head; do
        cat > "$work/$build.tfrc" <<EOF
    provider_installation {
      dev_overrides { "LNSD/multica" = "$work/$build-bin" }
      direct {}
    }
    EOF
        (cd "$work/config" && TF_CLI_CONFIG_FILE="$work/$build.tfrc" tofu providers schema -json) \
            > "$work/$build.json" 2> "$work/$build.log" \
            || { cat "$work/$build.log" >&2; exit 1; }
    done

    breaking="$(jq -r -s -f .github/schema-breaking.jq "$work/base.json" "$work/head.json")"
    if [ -n "$breaking" ]; then
        >&2 echo "Breaking schema changes since $base:"
        >&2 echo "$breaking"
        exit 1
    fi
    echo "No breaking schema change since $base."


## Commits

GITLINT_CONFIG := ".github/gitlint"

# Lint the messages of the commits in a range against the commit format (gitlint)
[group: 'commits']
git-commit-msg-check RANGE="origin/main..HEAD" *EXTRA_FLAGS:
    @echo "📝 Checking commit messages..."
    gitlint --config {{GITLINT_CONFIG}} --commits {{RANGE}} {{EXTRA_FLAGS}}


## Release

# Commits CHANGELOG.md and creates the tag, both signed with your own key, and
# pushes nothing: read the commit, then push it with the command printed at the end.
# The tag push starts the `release` workflow, which builds and publishes.
# Write release X.Y.Z's changelog, then make its signed commit and signed tag vX.Y.Z
[group: 'release']
release VERSION:
    #!/usr/bin/env bash
    set -euo pipefail
    version="{{VERSION}}"
    tag="v$version"
    if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
      >&2 echo "Version must be X.Y.Z, without a leading v: $version"
      exit 1
    fi

    # The release commit goes straight onto main, so main must be exactly what
    # is on the remote, with nothing else in the working tree.
    if [ "$(git branch --show-current)" != "main" ]; then
      >&2 echo "Release from main, not $(git branch --show-current)"
      exit 1
    fi
    if [ -n "$(git status --porcelain)" ]; then
      >&2 echo "The working tree has changes; commit or stash them first"
      exit 1
    fi
    git fetch --quiet --tags origin main
    if [ "$(git rev-parse HEAD)" != "$(git rev-parse origin/main)" ]; then
      >&2 echo "main is not origin/main; pull or push first"
      exit 1
    fi
    if git rev-parse --quiet --verify "refs/tags/$tag" > /dev/null; then
      >&2 echo "The tag $tag exists already"
      exit 1
    fi

    # The release commit changes only CHANGELOG.md, so the runs of its parent
    # stand for it. The workflow checks the same thing again on the tag.
    head="$(git rev-parse HEAD)"
    for workflow in test docs; do
      conclusion="$(gh run list --workflow "$workflow.yml" --commit "$head" --event push \
        --limit 1 --json conclusion --jq '.[0].conclusion')"
      if [ "$conclusion" != "success" ]; then
        >&2 echo "The $workflow workflow on $head is not green (${conclusion:-no run})"
        exit 1
      fi
    done

    just changelog-release "$version"
    git commit --gpg-sign --signoff --quiet \
      --message "chore(release): $tag" \
      -- CHANGELOG.md
    git tag --sign --message "$tag" "$tag"

    git --no-pager show HEAD
    echo
    echo "Signed commit and tag $tag are local only. Read the changelog above, then push both at once:"
    echo
    echo "    git push --atomic origin main refs/tags/$tag"
    echo
    echo "To start over instead: git tag -d $tag && git reset --hard origin/main"

# A hand-written `## X.Y.Z (Unreleased)` section at the top is only dated. Changes
# only CHANGELOG.md and commits nothing; `just release` runs it before it commits.
# Write release X.Y.Z's CHANGELOG.md section from the commits since the last tag (git-cliff)
[group: 'release']
changelog-release VERSION:
    #!/usr/bin/env bash
    set -euo pipefail
    version="{{VERSION}}"
    if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
      >&2 echo "Version must be X.Y.Z, without a leading v: $version"
      exit 1
    fi

    if [ "$(grep -m 1 '^## ' CHANGELOG.md)" = "## $version (Unreleased)" ]; then
      date="$(LC_ALL=C date -u '+%B %-d, %Y')"
      awk -v v="$version" -v d="$date" '
        !done && /^## / { $0 = "## " v " (" d ")"; done = 1 }
        { print }
      ' CHANGELOG.md > CHANGELOG.md.tmp
      mv CHANGELOG.md.tmp CHANGELOG.md
      exit 0
    fi

    # Only feat, fix and breaking commits make an entry (cliff.toml). Check before
    # writing, so a release with nothing to tell users leaves the file alone.
    section="$(git-cliff --unreleased --tag "v$version")"
    if ! grep -q '^\* ' <<< "$section"; then
      >&2 echo "No feat or fix commit since the last tag: nothing to release as $version"
      exit 1
    fi
    git-cliff --unreleased --tag "v$version" --prepend CHANGELOG.md


## Misc

PRECOMMIT_CONFIG := ".github/pre-commit-config.yaml"
PRECOMMIT_DEFAULT_HOOKS := "commit-msg pre-push"

# Install Git hooks; the Nix dev shell runs this on entry
[group: 'misc']
git-hooks-install HOOKS=PRECOMMIT_DEFAULT_HOOKS:
    pre-commit install --config {{PRECOMMIT_CONFIG}} {{replace_regex(HOOKS, "\\s*([a-z-]+)\\s*", "--hook-type $1 ")}}

# Run the Git hooks over every file, without committing
[group: 'misc']
git-hooks-run *EXTRA_FLAGS:
    pre-commit run --config {{PRECOMMIT_CONFIG}} --all-files --hook-stage manual {{EXTRA_FLAGS}}

# Remove Git hooks
[group: 'misc']
git-hooks-remove HOOKS=PRECOMMIT_DEFAULT_HOOKS:
    pre-commit uninstall --config {{PRECOMMIT_CONFIG}} {{replace_regex(HOOKS, "\\s*([a-z-]+)\\s*", "--hook-type $1 ")}}
