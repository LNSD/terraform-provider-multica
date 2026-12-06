# Display available commands and their descriptions (default target)
default:
    @just --list


## Build and test

# Build every package (go build)
[group: 'build']
build *EXTRA_FLAGS:
    go build ./... {{EXTRA_FLAGS}}

# Install the provider binary into GOBIN (go install)
[group: 'build']
install:
    go install .

# Run the unit tests (go test)
[group: 'test']
test *EXTRA_FLAGS:
    go test ./... {{EXTRA_FLAGS}}

# Run the acceptance tests; needs a running Multica server and MULTICA_* variables set
[group: 'test']
testacc *EXTRA_FLAGS:
    TF_ACC=1 go test ./... -v -timeout 120m {{EXTRA_FLAGS}}

# Prepare a fresh Multica server for the acceptance tests and print the MULTICA_*
# variables they read as KEY=VALUE lines. The server must run with APP_ENV=test
# and MULTICA_DEV_VERIFICATION_CODE=888888, so sign-in needs no email. The runtime
# is registered the way a daemon registers one; no daemon runs, so the tests can
# create agents on it but never execute a task. Needs curl and jq.
[group: 'test']
testacc-workspace SERVER_URL:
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

# Run the e2e suite (e2e/): Testcontainers starts a disposable Multica server and
# the tests check its state through the upstream `multica` CLI. Needs Docker. The
# CLI release matching internal/client/UPSTREAM_VERSION is downloaded once into
# .cache/, checked against the release's checksums. Needs curl and sha256sum.
[group: 'test']
e2e *EXTRA_FLAGS:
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
generate:
    go generate ./...


## Code formatting and linting

alias format := fmt

# Format Go code (gofmt -s)
[group: 'format']
fmt:
    @echo "✨ Formatting code..."
    gofmt -s -w .

alias format-check := fmt-check

# Check formatting without writing, listing the files gofmt would change
[group: 'format']
fmt-check:
    #!/usr/bin/env bash
    set -e # Exit on error
    echo "✨ Checking formatting..."
    unformatted="$(gofmt -s -l .)"
    if [ -n "$unformatted" ]; then
        >&2 echo "Not gofmt-clean (run 'just fmt'):"
        >&2 echo "$unformatted"
        exit 1
    fi

# Vet Go code (go vet)
[group: 'check']
vet:
    @echo "🔍 Vetting code..."
    go vet ./...


## Commits

GITLINT_CONFIG := ".github/gitlint"

# Lint the messages of the commits in a range against the commit format (gitlint)
[group: 'commits']
check-commit-msg RANGE="origin/main..HEAD" *EXTRA_FLAGS:
    @echo "📝 Checking commit messages..."
    gitlint --config {{GITLINT_CONFIG}} --commits {{RANGE}} {{EXTRA_FLAGS}}


## Misc

PRECOMMIT_CONFIG := ".github/pre-commit-config.yaml"
PRECOMMIT_DEFAULT_HOOKS := "commit-msg pre-push"

# Install Git hooks; the Nix dev shell runs this on entry
[group: 'misc']
install-git-hooks HOOKS=PRECOMMIT_DEFAULT_HOOKS:
    pre-commit install --config {{PRECOMMIT_CONFIG}} {{replace_regex(HOOKS, "\\s*([a-z-]+)\\s*", "--hook-type $1 ")}}

# Run the Git hooks over every file, without committing
[group: 'misc']
run-git-hooks *EXTRA_FLAGS:
    pre-commit run --config {{PRECOMMIT_CONFIG}} --all-files --hook-stage manual {{EXTRA_FLAGS}}

# Remove Git hooks
[group: 'misc']
remove-git-hooks HOOKS=PRECOMMIT_DEFAULT_HOOKS:
    pre-commit uninstall --config {{PRECOMMIT_CONFIG}} {{replace_regex(HOOKS, "\\s*([a-z-]+)\\s*", "--hook-type $1 ")}}
