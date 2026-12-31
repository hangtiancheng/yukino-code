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
    hash = "sha256-fCVPMbminlDPWl8FEAGpQ/QKfQ+da6USxGSYIePLWJU=";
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
    node --input-type=module - "$out/lib/yukino/packages/yukino/dist/lib/index.js" <<'JS'
    import { strict as assert } from "node:assert";
    import { dirname } from "node:path";
    process.env.npm_config_arch = "missing";
    process.env.PATH = "";
    const { processImage, GrepTool, BashTool } = await import(process.argv[2]);
    const cwd = dirname(dirname(dirname(process.argv[2])));
    const search = await new GrepTool().execute({ cwd }, { path: "package.json", pattern: "@yukino.js/yukino" });
    assert.equal(search.isError, false);
    assert.match(search.output, /^package\.json:\d+:/);
    const shell = await new BashTool().execute({ cwd }, { command: "cat package.json | rg '@yukino.js/yukino'" });
    assert.equal(shell.isError, false, shell.output);
    assert.match(shell.output, /just-bash/);
    assert.ok(shell.output.includes('"name": "@yukino.js/yukino"'));
    const bytes = Buffer.from("R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==", "base64");
    const result = await processImage({ bytes });
    assert.equal(result.mediaType, "image/png");
    assert.equal(result.width, 1);
    assert.equal(result.height, 1);
    JS
    runHook postInstallCheck
  '';

  meta = {
    inherit (packageJson) description homepage;
    license = lib.licenses.mit;
    mainProgram = "yukino";
    platforms = pnpm.meta.platforms;
  };
})
