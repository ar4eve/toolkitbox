{
  description = "Toolkitbox: local-first terminal dashboard for MCP servers, skills, and agents";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      sources = {
        x86_64-linux = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.0/toolkitbox-linux-amd64"; hash = "sha256-48twm5vx/hX0kPI/7TVEbErlNQDeTH0q53CDKFXcgmg="; };
        aarch64-linux = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.0/toolkitbox-linux-arm64"; hash = "sha256-hxYBArC2i2mGjwHUm3Fe//V+J5pccRWlfo9Hgm6EJLQ="; };
        x86_64-darwin = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.0/toolkitbox-darwin-amd64"; hash = "sha256-ESucYqRg0q8eSsUfI7kEyX2EB7IByf34rFlDv3NlN9k="; };
        aarch64-darwin = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.0/toolkitbox-darwin-arm64"; hash = "sha256-YV7bkSkp6Gg1oed6VQTj2c3aeXQWgPrpZA1puVAjskM="; };
      };
    in {
      packages = forAllSystems (system:
        let
          source = sources.${system};
          toolkitbox = nixpkgs.legacyPackages.${system}.stdenvNoCC.mkDerivation {
            pname = "toolkitbox";
            version = "0.10.0";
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
