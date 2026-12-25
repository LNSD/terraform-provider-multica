{
  description = "Development environment for terraform-provider-multica";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { nixpkgs, flake-utils, ... }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = nixpkgs.legacyPackages.${system};

        # lorecraft checks the agent-facing docs (docs/__meta__, docs/code)
        # and the agent skills. It is a Python tool published on PyPI, so
        # run the pinned release through uvx on the Python from this flake.
        lorecraftVersion = "0.4.0";
        lorecraft = pkgs.writeShellScriptBin "lorecraft" ''
          export UV_PYTHON_DOWNLOADS=never
          exec ${pkgs.uv}/bin/uvx --python ${pkgs.python314}/bin/python3 \
            lorecraft@${lorecraftVersion} "$@"
        '';
        # `lc` is lorecraft's short name.
        lc = pkgs.writeShellScriptBin "lc" ''
          exec ${lorecraft}/bin/lorecraft "$@"
        '';
      in
      {
        devShells.default = pkgs.mkShell {
          packages = [
            pkgs.go # satisfies the `go` minimum in go.mod
            pkgs.gopls
            # Lints Go code against the rules in docs/code (`just lint`).
            pkgs.golangci-lint
            pkgs.just
            pkgs.goreleaser
            # Writes the release section of CHANGELOG.md (`just changelog-release`).
            pkgs.git-cliff
            pkgs.gnupg
            # Acceptance tests (TF_ACC=1) need a Terraform-compatible CLI.
            # Terraform itself is unfree (BSL) in nixpkgs, so use OpenTofu;
            # CI installs Terraform from HashiCorp for its second run.
            pkgs.opentofu
            # `just test-e2e` downloads the multica CLI release with curl.
            pkgs.curl
            # `just release` and `just schema-breaking-check` read and write Git.
            pkgs.git
            # `just release` reads workflow runs; `scripts/upstream-versions.sh`
            # lists the Multica releases.
            pkgs.gh
            # `just schema-breaking-check` compares two provider schemas.
            pkgs.jq
            # Agent-facing docs checks: `lorecraft check`.
            lorecraft
            lc
            # Commit message lint (`just git-commit-msg-check`) and the Git hooks
            # that run it on every commit (`just git-hooks-install`).
            pkgs.gitlint
            pkgs.pre-commit
          ];

          # Use the Go from this shell; never let `go` download the
          # toolchain named in go.mod behind our back.
          GOTOOLCHAIN = "local";

          shellHook = ''
            # Point the acceptance test framework at OpenTofu, unless a CLI
            # is already chosen (CI's Terraform run sets it).
            export TF_ACC_TERRAFORM_PATH="''${TF_ACC_TERRAFORM_PATH:-${pkgs.opentofu}/bin/tofu}"
            # The framework's default provider namespace "-" is valid only on
            # registry.opentofu.org, so OpenTofu refuses to init without this.
            export TF_ACC_PROVIDER_NAMESPACE="lnsd"

            # Install the commit-msg and pre-push hooks on entry, so nobody
            # has to remember a manual step. Skipped outside a Git checkout.
            if git rev-parse --git-dir >/dev/null 2>&1; then
              just git-hooks-install >/dev/null \
                || echo "warning: Git hooks not installed; run 'just git-hooks-install'" >&2
            fi
          '';
        };
      });
}
