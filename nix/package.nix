{
  bash,
  callPackage,
  fetchPnpmDeps,
  lib,
  makeWrapper,
  nodejs-slim_24,
  pnpmConfigHook,
  srcRoot,
  stdenvNoCC,
}:
let
  packageJson = lib.importJSON (srcRoot + "/packages/yukino/package.json");
  rootPackageJson = lib.importJSON (srcRoot + "/package.json");
  pnpm = callPackage ./pnpm.nix {
    version = lib.removePrefix "pnpm@" rootPackageJson.packageManager;
  };
  src = lib.fileset.toSource {
    root = srcRoot;
    fileset = lib.fileset.unions [
      (srcRoot + "/.npmrc")
      (srcRoot + "/package.json")
      (srcRoot + "/pnpm-lock.yaml")
      (srcRoot + "/pnpm-workspace.yaml")
      (srcRoot + "/packages/yukino/package.json")
      (srcRoot + "/packages/yukino/src")
      (srcRoot + "/packages/yukino/tsconfig.build.json")
      (srcRoot + "/packages/yukino/tsconfig.json")
      (srcRoot + "/packages/yukino/tsup.config.ts")
    ];
  };
in
stdenvNoCC.mkDerivation (finalAttrs: {
  pname = "yukino";
  inherit (packageJson) version;
  inherit src;

  pnpmWorkspaces = [ "${packageJson.name}..." ];
  pnpmDeps = fetchPnpmDeps {
    inherit (finalAttrs) pname src pnpmWorkspaces;
    inherit pnpm;
    fetcherVersion = 5;
    hash = "sha256-kPA8dx2LRuACkEHhCXfhDgla5Oxl9R2b26FIdPzjdg0=";
  };

  nativeBuildInputs = [ makeWrapper nodejs-slim_24 pnpm pnpmConfigHook ];
  env = {
    HUSKY = "0";
    pnpm_config_offline = "true";
  };

  buildPhase = ''
    runHook preBuild
    pnpm --filter ${packageJson.name} run build
    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall

    rm -rf node_modules packages/yukino/node_modules
    pnpm --filter ${packageJson.name} install --offline --frozen-lockfile --ignore-scripts --prod

    packageDir="$out/lib/yukino/packages/yukino"
    mkdir -p "$out/bin" "$packageDir"
    cp -R node_modules "$out/lib/yukino/"
    cp -R packages/yukino/{dist,package.json} "$packageDir/"
    if [ -d packages/yukino/node_modules ]; then
      cp -R packages/yukino/node_modules "$packageDir/"
    fi
    makeWrapper ${lib.getExe nodejs-slim_24} "$out/bin/yukino" \
      --add-flags "$packageDir/${packageJson.bin.yukino}" \
      --suffix PATH : ${lib.makeBinPath [ bash nodejs-slim_24 ]}

    runHook postInstall
  '';

  doInstallCheck = true;
  installCheckPhase = ''
    runHook preInstallCheck
    test "$("$out/bin/yukino" --version)" = "${packageJson.version}"
    "$out/bin/yukino" --help >/dev/null
    runHook postInstallCheck
  '';

  meta = {
    inherit (packageJson) description homepage;
    license = lib.licenses.mit;
    mainProgram = "yukino";
    platforms = pnpm.meta.platforms;
  };
})
