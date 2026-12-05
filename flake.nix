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
      in
      {
        devShells.default = pkgs.mkShell {
          packages = [
            pkgs.go # satisfies the `go` minimum in go.mod
            pkgs.gopls
            pkgs.gnumake
            pkgs.goreleaser
            pkgs.gnupg
            # Acceptance tests (TF_ACC=1) need a Terraform-compatible CLI.
            # Terraform itself is unfree (BSL) in nixpkgs, so use OpenTofu.
            pkgs.opentofu
          ];

          # Use the Go from this shell; never let `go` download the
          # toolchain named in go.mod behind our back.
          GOTOOLCHAIN = "local";

          # Point the acceptance test framework at OpenTofu.
          shellHook = ''
            export TF_ACC_TERRAFORM_PATH="${pkgs.opentofu}/bin/tofu"
          '';
        };
      });
}
