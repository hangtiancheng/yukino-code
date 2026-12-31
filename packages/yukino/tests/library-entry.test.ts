import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { load } from "cheerio";
import { describe, expect, it } from "vitest";
import { z } from "zod";

import pkg from "../package.json";
import { uiOnlyPattern } from "../tsup.config.js";

const pkgRoot = join(dirname(fileURLToPath(import.meta.url)), "..");
const libDir = join(pkgRoot, "dist", "lib");
const cliEntry = join(pkgRoot, "dist", "main.js");
const remoteBrowserDir = join(pkgRoot, "dist", "browser", "dist");

// Module specifiers quoted in import/export statements (including dynamic import).
const moduleSpecifier = /(?:from|import)\s*\(?\s*["']([^"']+)["']/g;
// JSDoc examples may quote specifiers that are not real dependencies.
const stripComments = (text: string): string =>
  text.replace(/\/\*[\s\S]*?\*\//g, "").replace(/^\s*\/\/.*$/gm, "");

describe("cli entry (dist/main.js)", () => {
  it("keeps the shebang for the bin target", () => {
    expect(existsSync(cliEntry)).toBe(true);
    expect(
      readFileSync(cliEntry, "utf-8").startsWith("#!/usr/bin/env node"),
    ).toBe(true);
  });

  it("ships an installable Remote app with its complete static bundle", () => {
    const read = (file: string) =>
      readFileSync(join(remoteBrowserDir, file), "utf8");
    const $ = load(read("index.html"));
    expect($('link[rel="manifest"]').attr("href")).toBe(
      "/manifest.webmanifest",
    );
    expect($('script[src="/registerSW.js"]')).toHaveLength(1);
    expect(read("registerSW.js")).toContain("/sw.js");
    const worker = read("sw.js");
    for (const [selector, attribute] of [
      ['script[type="module"]', "src"],
      ['link[rel="stylesheet"]', "href"],
      ['link[rel="apple-touch-icon"]', "href"],
    ]) {
      const path = z
        .string()
        .startsWith("/")
        .parse($(selector).attr(attribute));
      expect(existsSync(join(remoteBrowserDir, path)), path).toBe(true);
      expect(worker).toContain(path.slice(1));
    }
    const manifest = z
      .object({
        name: z.literal("Yukino Remote"),
        start_url: z.literal("/"),
        scope: z.literal("/"),
        display: z.literal("standalone"),
        icons: z.array(
          z.object({
            src: z.string(),
            sizes: z.string(),
            purpose: z.string().optional(),
          }),
        ),
      })
      .parse(JSON.parse(read("manifest.webmanifest")));
    expect(manifest.icons).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ sizes: "192x192" }),
        expect.objectContaining({ sizes: "512x512", purpose: "maskable" }),
      ]),
    );
    expect(
      manifest.icons.some((icon) => icon.sizes === "512x512" && !icon.purpose),
    ).toBe(true);
    for (const icon of manifest.icons) {
      const png = readFileSync(join(remoteBrowserDir, icon.src));
      expect(`${png.readUInt32BE(16)}x${png.readUInt32BE(20)}`).toBe(
        icon.sizes,
      );
    }
  });
});

describe("library entry (dist/lib)", () => {
  it("imports no ui-only dependency or src/ui module", () => {
    for (const file of readdirSync(libDir)) {
      if (!file.endsWith(".js") && !file.endsWith(".d.ts")) {
        continue;
      }
      const code = stripComments(readFileSync(join(libDir, file), "utf-8"));
      for (const [, specifier] of code.matchAll(moduleSpecifier)) {
        expect(
          uiOnlyPattern.test(specifier),
          `${file} must not import the ui-only dependency "${specifier}"`,
        ).toBe(false);
        expect(
          specifier.startsWith("@/ui"),
          `${file} must not import the UI layer via "${specifier}"`,
        ).toBe(false);
      }
    }
  });

  it("leaks no unresolved @/ type imports", () => {
    for (const file of readdirSync(libDir)) {
      if (!file.endsWith(".d.ts")) {
        continue;
      }
      const code = stripComments(readFileSync(join(libDir, file), "utf-8"));
      expect(
        /["']@\/[^"']*["']/.exec(code),
        `${file} must not leak unresolved @/ type imports`,
      ).toBeNull();
    }
  });

  it("publishes exactly the public Go modules with declarations", () => {
    const go = join(pkgRoot, "../../apps/yukino");
    const modules = readdirSync(go, { withFileTypes: true }).flatMap(
      (entry) => {
        if (
          !entry.isDirectory() ||
          ["cmd", "examples", "tests", "internal", "testdata"].includes(
            entry.name,
          )
        ) {
          return [];
        }
        const files = readdirSync(join(go, entry.name), {
          recursive: true,
          encoding: "utf8",
        }).filter((name) => name.endsWith(".go") && !name.endsWith("_test.go"));
        if (!files.length) {
          return [];
        }
        expect(entry.name).toMatch(/^[a-z][a-z0-9]*(_[a-z0-9]+)*$/);
        for (const file of files) {
          expect(dirname(file), entry.name + "/" + file).toBe(".");
        }
        return ["./" + entry.name.replaceAll("_", "-")];
      },
    );
    expect(Object.keys(pkg.exports).sort()).toEqual(
      [".", "./package.json", ...modules].sort(),
    );
    for (const entry of Object.values(pkg.exports)) {
      if (typeof entry !== "string") {
        expect(existsSync(join(pkgRoot, entry.types)), entry.types).toBe(true);
      }
    }
  });

  it("matches the published session declarations to the Node exports", () => {
    const fixture = join(pkgRoot, "tests", "fixtures", "library-entry.ts");
    execFileSync(
      process.execPath,
      [
        fileURLToPath(import.meta.resolve("typescript/bin/tsc")),
        "--module",
        "nodenext",
        "--target",
        "esnext",
        "--strict",
        "--skipLibCheck",
        "--noEmit",
        fixture,
      ],
      { cwd: pkgRoot },
    );
    execFileSync(process.execPath, [fixture], { cwd: pkgRoot });
  }, 30_000);

  it("loads public subpaths in plain Node", () => {
    const script = `
      import assert from "node:assert/strict";
      import pkg from "@yukino.js/yukino/package.json" with { type: "json" };
      await assert.rejects(import("@yukino.js/yukino/sdk"), { code: "ERR_PACKAGE_PATH_NOT_EXPORTED" });
      for (const path of Object.keys(pkg.exports)) {
        if (path === "." || path === "./package.json") continue;
        await import(pkg.name + path.slice(1));
      }
      for (const [path, name] of Object.entries({
        agent: "Agent", config: "loadConfig", llm: "createClient", tools: "ToolRegistry",
        mcp: "MCPManager", permissions: "PermissionChecker", session: "SessionManager",
        images: "processImage", rpc: "parseRpcRequest", remote: "RemoteServer",
      })) {
        const mod = await import(pkg.name + "/" + path);
        assert.equal(typeof mod[name], "function", name);
      }
    `;
    execFileSync(process.execPath, ["--input-type=module", "--eval", script], {
      cwd: pkgRoot,
    });
  });

  it("loads the tools entry and runs Grep and Bash without native executables", () => {
    const script = `
      import assert from "node:assert/strict";
      import { registerHooks } from "node:module";
      let attempted = false;
      registerHooks({
        resolve(specifier, context, nextResolve) {
          if (specifier === "@vscode/ripgrep") {
            attempted = true;
            throw new Error("Missing ripgrep");
          }
          return nextResolve(specifier, context);
        },
      });
      const { BashTool, GrepTool } = await import("@yukino.js/yukino/tools");
      assert.equal(attempted, false);
      const result = await new GrepTool().execute({ cwd: process.cwd() }, { pattern: "@yukino.js/yukino", path: "package.json" });
      assert.equal(attempted, true);
      assert.equal(result.isError, false);
      assert.ok(result.output.startsWith("package.json:"));
      const shell = await new BashTool().execute({ cwd: process.cwd() }, { command: "cat package.json | rg '@yukino.js/yukino'" });
      assert.equal(shell.isError, false, shell.output);
      assert.match(shell.output, /just-bash/);
      assert.match(shell.output, /"name": "@yukino.js\\/yukino"/);
    `;
    execFileSync(process.execPath, ["--input-type=module", "--eval", script], {
      cwd: pkgRoot,
      env: { ...process.env, PATH: "" },
    });
  });

  it("loads when optional telemetry dependencies are unavailable", () => {
    const script = `
      import assert from "node:assert/strict";
      import { registerHooks } from "node:module";
      registerHooks({
        resolve(specifier, context, nextResolve) {
          if (["@langfuse/", "@opentelemetry/", "@sentry/"].some(prefix => specifier.startsWith(prefix))) {
            throw new Error("Optional telemetry dependency unavailable: " + specifier);
          }
          return nextResolve(specifier, context);
        },
      });
      const { createTelemetryRuntime, parseExporterTypes, initializeTelemetry, getTelemetryRuntime } = await import("@yukino.js/yukino/telemetry");
      assert.deepEqual(parseExporterTypes("otlp, console, none"), ["otlp", "console"]);
      await assert.rejects(createTelemetryRuntime(), /Optional telemetry dependency unavailable/);
      process.env.OTEL_SDK_DISABLED = "false";
      process.env.OTEL_TRACES_EXPORTER = "console";
      const initialRuntime = getTelemetryRuntime();
      await initializeTelemetry();
      assert.equal(getTelemetryRuntime(), initialRuntime);
      await getTelemetryRuntime().flush();
    `;

    expect(() =>
      execFileSync(
        process.execPath,
        ["--input-type=module", "--eval", script],
        {
          cwd: pkgRoot,
          encoding: "utf-8",
        },
      ),
    ).not.toThrow();
  });
});
