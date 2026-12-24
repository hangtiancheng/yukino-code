import { execFileSync } from "node:child_process";
import { existsSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "../../..");
const output = resolve(
  import.meta.dirname,
  "../modules/yukino-harness/android/build/generated/jniLibs",
);
const run = (command, args, env = {}) =>
  execFileSync(command, args, {
    cwd: root,
    stdio: "inherit",
    env: { ...process.env, ...env },
  });

if (!existsSync(resolve(root, "apps/yukino/remote/browser/dist/index.html"))) {
  run("pnpm", ["--filter", "@yukino.js/yukino", "build:browser"]);
  run("make", ["-C", "apps/yukino", "sync-browser-dist"]);
}
run(
  "go",
  [
    "build",
    "-trimpath",
    "-ldflags=-s -w",
    "-o",
    resolve(output, "arm64-v8a/libyukino.so"),
    "./apps/yukino/cmd/yukino",
  ],
  {
    GOOS: "android",
    GOARCH: "arm64",
    CGO_ENABLED: "0",
  },
);
