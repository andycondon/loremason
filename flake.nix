{
  description = "The programs that foreman docs check runs";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { self, nixpkgs }:
    let
      systems = [ "aarch64-darwin" "aarch64-linux" "x86_64-linux" ];
      forEachSystem = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
      # The browser mmdc draws with. nixpkgs gives mmdc one on Linux alone, so this
      # is the one its Playwright package has for the Mac too. Chrome's sandbox
      # doesn't start on GitHub's runners or in a container, and a bare container
      # has no font, without which text has no size and a diagram fails.
      browser =
        pkgs:
        let
          linux = pkgs.lib.optionalString pkgs.stdenv.hostPlatform.isLinux;
          fonts = pkgs.makeFontsConf { fontDirectories = [ pkgs.dejavu_fonts ]; };
        in
        pkgs.writeShellScriptBin "chromium" ''
          ${linux "export FONTCONFIG_FILE=${fonts}"}
          exec ${pkgs.playwright-driver.components.chromium-headless-shell}/*/chrome-headless-shell ${linux "--no-sandbox"} "$@"
        '';
    in
    {
      # lychee for links, Vale for style and Mermaid's mmdc for diagrams, at the
      # versions flake.lock holds. `nix flake update` moves them.
      packages = forEachSystem (pkgs: rec {
        default = docs-tools;
        docs-tools = pkgs.buildEnv {
          name = "docs-tools";
          paths = [
            pkgs.lychee
            pkgs.vale
            (pkgs.mermaid-cli.override { chromium = browser pkgs; })
          ];
        };
      });
    };
}
