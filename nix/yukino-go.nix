{
  buildGoModule,
  lib,
  srcRoot,
  yukino,
}:
let
  src = srcRoot + "/apps/yukino";
  version = lib.strings.trim (builtins.readFile (src + "/LATEST"));
  browser = "${yukino}/lib/yukino/packages/yukino/dist/browser/dist";
in
buildGoModule {
  pname = "yukino-go";
  inherit src version;
  vendorHash = "sha256-BzucNASOscVastUDXHL23BUkR6RGkFqlu7MfLyqNTjI=";
  subPackages = [ "cmd/yukino" ];
  ldflags = [
    "-s"
    "-w"
  ];

  postConfigure = ''
    mkdir -p remote/browser
    rm -rf remote/browser/dist
    cp -R ${browser} remote/browser/dist
  '';

  checkPhase = ''
    runHook preCheck
    go test -run '^(TestCLI|TestInvocation|TestParseUpdateArgs|TestEmitStreamJSONContract|TestBrowser.*)$' ./cmd/yukino ./remote
    runHook postCheck
  '';

  doInstallCheck = true;
  installCheckPhase = ''
    runHook preInstallCheck
    test "$("$out/bin/yukino" --version)" = "${version}"
    "$out/bin/yukino" --help >/dev/null
    runHook postInstallCheck
  '';

  meta = {
    inherit (yukino.meta) homepage platforms;
    description = "Yukino terminal coding agent (Go)";
    license = lib.licenses.mit;
    mainProgram = "yukino";
  };
}
