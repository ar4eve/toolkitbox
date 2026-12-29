{
  description = "Toolkitbox: local-first terminal dashboard for MCP servers, skills, and agents";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      sources = {
        x86_64-linux = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox-linux-amd64"; hash = "sha256-easKHvef4PgX344DHOTNOCi9fX0tOF/h/09vAmhcr4g="; };
        aarch64-linux = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox-linux-arm64"; hash = "sha256-jItD1H9xuKfkszyqqpaRdSdZzFw4OxwB8ZAlvORfeig="; };
        x86_64-darwin = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox-darwin-amd64"; hash = "sha256-ZUHS2d2U5NK0ZIE0/s7fpztmLAjc97AmYl2+Dpep0G0="; };
        aarch64-darwin = { url = "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox-darwin-arm64"; hash = "sha256-3o8WfUNp0EQbTwH46Eat45di7RZ3KHjWKDmhwbv1fS0="; };
      };
    in {
      packages = forAllSystems (system:
        let
          source = sources.${system};
          toolkitbox = nixpkgs.legacyPackages.${system}.stdenvNoCC.mkDerivation {
            pname = "toolkitbox";
            version = "0.10.1";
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
