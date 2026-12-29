{
  description = "Toolkitbox: local-first terminal dashboard for MCP servers, skills, and agents";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      sources = {
        x86_64-linux = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.1/toolkitbox-linux-amd64"; hash = "sha256-sTaT9yS8NBRWWyed8DSAoPy7YkRq5Ke17E8plrQlhOY="; };
        aarch64-linux = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.1/toolkitbox-linux-arm64"; hash = "sha256-c86+fcKNtngyzU0YITwxN3RZ+R3DBemx92JISv0KXA8="; };
        x86_64-darwin = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.1/toolkitbox-darwin-amd64"; hash = "sha256-8Osn2GLOr+Sxul1pkBCH6rXaPFOzdjLOZBMn7E5j3y8="; };
        aarch64-darwin = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.1/toolkitbox-darwin-arm64"; hash = "sha256-es4QuE/Pl4A2VCTr4n8nOjdjfXUgt6yyIuPyMC82Jno="; };
      };
    in {
      packages = forAllSystems (system:
        let
          source = sources.${system};
          toolkitbox = nixpkgs.legacyPackages.${system}.stdenvNoCC.mkDerivation {
            pname = "toolkitbox";
            version = "0.9.1";
            src = nixpkgs.legacyPackages.${system}.fetchurl { inherit (source) url hash; };
            dontUnpack = true;
            installPhase = ''
              runHook preInstall
              install -Dm755 "$src" "$out/bin/toolkitbox"
              runHook postInstall
            '';
            meta = with nixpkgs.lib; {
              description = "Terminal dashboard for managing MCP servers, skills, and agents across AI coding tools";
              homepage = "https://ar4eve.github.io/toolkitbox/";
              license = licenses.asl20;
              sourceProvenance = [ sourceTypes.binaryNativeCode ];
              mainProgram = "toolkitbox";
              platforms = platforms.unix;
            };
          };
        in {
          default = toolkitbox;
          toolkitbox = toolkitbox;
        });

      apps = forAllSystems (system: {
        default = {
          type = "app";
          program = "${self.packages.${system}.default}/bin/toolkitbox";
        };
      });
    };
}
