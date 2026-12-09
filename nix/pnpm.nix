{
  fetchurl,
  lib,
  nodejs-slim_24,
  stdenvNoCC,
  version,
}:
let
  platforms = {
    aarch64-linux = {
      suffix = "linux-arm64-musl";
      hash = "sha512-xba+00wZJ8Um6rBJJjWl88uJj0tydB8dtomvjlCLvi0uL32vpa9CRP8Vv26FIXvbiZ1bo2RCzYt/eChxJVV52w==";
    };
    x86_64-linux = {
      suffix = "linux-x64-musl";
      hash = "sha512-e6IqzVNkPa7srFKJKnY23uWJ+qz0LaRWiTUo/sHfFXRRMRzB5uNOr6qWWip/jqhdGwU91n9J7LrEYZ6e0tRczw==";
    };
    aarch64-darwin = {
      suffix = "darwin-arm64";
      hash = "sha512-0O8tdQ8ijlPJudXspLMTcitMkdBEz6uUflazL5uQE0WMs85oQIp0U+5hfEktMFB64QqEhjqlvvujTwbzdr9oMg==";
    };
  };
  inherit (platforms.${stdenvNoCC.hostPlatform.system}) suffix hash;
in
stdenvNoCC.mkDerivation {
  pname = "pnpm";
  inherit version;

  src = fetchurl {
    url = "https://registry.npmjs.org/@pnpm/exe.${suffix}/-/exe.${suffix}-${version}.tgz";
    inherit hash;
  };

  dontStrip = true;
  installPhase = ''
    runHook preInstall
    install -Dm755 pnpm "$out/bin/pnpm"
    runHook postInstall
  '';

  passthru.nodejs-slim = nodejs-slim_24;
  meta.mainProgram = "pnpm";
  meta.platforms = builtins.attrNames platforms;
}
