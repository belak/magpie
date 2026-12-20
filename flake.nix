{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

    flake-parts = {
      url = "github:hercules-ci/flake-parts";
      inputs.nixpkgs-lib.follows = "nixpkgs";
    };
  };

  outputs =
    inputs@{
      flake-parts,
      nixpkgs,
      ...
    }:
    flake-parts.lib.mkFlake { inherit inputs; } {
      systems = [
        "aarch64-linux"
        "x86_64-linux"
        "aarch64-darwin"
      ];

      perSystem =
        {
          lib,
          pkgs,
          system,
          ...
        }:
        let
          version = "0.0.1-dev";

          magpie = pkgs.buildGoModule {
            pname = "magpie";
            inherit version;
            src = ./.;
            vendorHash = "sha256-oz3NMENI3CWPvDKtjIb/GUEb/qPVgvQf5S54eKQSJ3M=";
            subPackages = [ "cmd/magpie" ];
            ldflags = [
              "-s"
              "-w"
              "-X main.version=v${version}"
            ];
            meta.mainProgram = "magpie";
          };
        in
        {
          formatter = pkgs.treefmt.withConfig {
            runtimeInputs = [
              pkgs.nixfmt
              pkgs.gotools
            ];
            settings = builtins.fromTOML (builtins.readFile ./treefmt.toml);
          };

          _module.args.pkgs = import nixpkgs {
            inherit system;
            overlays = [
              (final: prev: {
                local = lib.filesystem.packagesFromDirectoryRecursive {
                  callPackage = final.callPackage;
                  directory = ./nix/pkgs;
                };
              })
            ];
          };

          devShells.default = pkgs.mkShell {
            packages = with pkgs; [
              go
              gopls
              golangci-lint
              treefmt
              nixfmt
              gotools
              git
              just
              reflex

              local.sqlc
              local.templ
            ];
          };

          packages = {
            default = magpie;
            inherit magpie;
          };
        };
    };
}
