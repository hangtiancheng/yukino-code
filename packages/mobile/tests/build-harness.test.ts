import { join } from "node:path";
import { expect, test } from "vitest";
import { harnessBuildArgs } from "../scripts/build-harness.mjs";

test("debug builds retain symbols and disable optimizations only in Yukino", () => {
  const args = harnessBuildArgs("debug");
  expect(args).toContain(
    "-gcflags=github.com/hangtiancheng/yukino-code/apps/yukino/...=-N -l",
  );
  expect(args.some((arg) => arg.startsWith("-ldflags"))).toBe(false);
  expect(args[args.indexOf("-o") + 1]).toContain(
    join("jniLibs", "debug", "arm64-v8a", "libyukino.so"),
  );
});

test("standalone and release builds strip symbols and keep Go optimizations", () => {
  const args = harnessBuildArgs("release");
  expect(harnessBuildArgs()).toEqual(args);
  expect(args).toContain("-ldflags=-s -w");
  expect(args.some((arg) => arg.startsWith("-gcflags"))).toBe(false);
  expect(args[args.indexOf("-o") + 1]).toContain(
    join("jniLibs", "release", "arm64-v8a", "libyukino.so"),
  );
  expect(() => harnessBuildArgs("unknown")).toThrow("debug or release");
});
