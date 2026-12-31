{
  description = "Yukino terminal coding agent";

  inputs.nixpkgs.url = "tarball+https://releases.nixos.org/nixos/unstable/nixos-26.11pre1119549.d5cc68339997/nixexprs.tar.xz";

  outputs =
    { self, nixpkgs }:
    let
      forSystems = nixpkgs.lib.genAttrs [ "aarch64-linux" "x86_64-linux" "aarch64-darwin" ];
    in
    {
      packages = forSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          yukino = pkgs.callPackage ./nix/yukino.nix { srcRoot = ./.; };
        in
        {
          inherit yukino;
          yukino-go = pkgs.callPackage ./nix/yukino-go.nix {
            inherit yukino;
            srcRoot = ./.;
          };
          default = yukino;
        }
      );

      checks = forSystems (system: {
        inherit (self.packages.${system}) yukino-go;
      });

      apps = forSystems (system: {
        default = {
          type = "app";
          program = "${self.packages.${system}.yukino}/bin/yukino";
          meta.description = "Yukino terminal coding agent";
        };
        yukino-go = {
          type = "app";
          program = "${self.packages.${system}.yukino-go}/bin/yukino";
          meta.description = "Yukino terminal coding agent (Go)";
        };
      });
    };
}
