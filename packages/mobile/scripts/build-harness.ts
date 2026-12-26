import { execFileSync } from "node:child_process";
import type { ExecFileSyncOptions } from "node:child_process";
import { existsSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "../../..");
const output = resolve(
  import.meta.dirname,
  "../modules/yukino-harness/android/build/generated/jniLibs",
);

export function harnessBuildArgs(variant = "release"): string[] {
  if (variant !== "debug" && variant !== "release") {
    throw new Error("Expected a debug or release harness build");
  }
  return [
    "build",
    "-trimpath",
    variant === "debug"
      ? "-gcflags=github.com/hangtiancheng/yukino-code/apps/yukino/...=-N -l"
      : "-ldflags=-s -w",
    "-o",
    resolve(output, variant, "arm64-v8a/libyukino.so"),
    "./apps/yukino/cmd/yukino",
  ];
}

if (import.meta.main) {
  const args = harnessBuildArgs(process.argv[2]);
  const options: ExecFileSyncOptions = { cwd: root, stdio: "inherit" };
  if (
    !existsSync(resolve(root, "apps/yukino/remote/browser/dist/index.html"))
  ) {
    execFileSync(
      "pnpm",
      ["--filter", "@yukino.js/yukino", "build:browser"],
      options,
    );
    execFileSync("make", ["-C", "apps/yukino", "sync-browser-dist"], options);
  }
  execFileSync("go", args, {
    ...options,
    env: { ...process.env, GOOS: "android", GOARCH: "arm64" },
  });
}
