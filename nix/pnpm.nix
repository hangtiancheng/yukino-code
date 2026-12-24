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
      hash = "sha512-QLxTQdIv48YhEDVpqjjWPO1DHOalo0mHKf64yxwFpItf0M1oJS9+DdGj2OKB6g65ZIB9RAsImV4rOl66Zm/VqQ==";
    };
    x86_64-linux = {
      suffix = "linux-x64-musl";
      hash = "sha512-zUBAx9QItglXuR1ds6BYCNi/K+jYzIshfOUZca8wrbarVv9l6dsck7YDTV5Lu/I5slG5+N83wo7txij9azzdnQ==";
    };
    aarch64-darwin = {
      suffix = "darwin-arm64";
      hash = "sha512-TORKHG9GItCv7/14kQ6zZXSn/bygexOmhQGQnGHNVMjOZnIGO//3tgyXFJGYUhsVCst9F3JllzvWfFikxpE9HA==";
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
