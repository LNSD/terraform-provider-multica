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
