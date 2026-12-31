import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { cp } from "node:fs/promises";
import { builtinModules, createRequire } from "node:module";
import { dirname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

import { defineConfig } from "tsup";
import type { Options } from "tsup";
import type * as TypeScript from "typescript";

// tsup does not re-export the esbuild Plugin type used by `esbuildPlugins`;
// recover it from the Options type so standalone plugin consts stay typed.
type EsbuildPlugin = NonNullable<Options["esbuildPlugins"]>[number];

const __dirname = dirname(fileURLToPath(import.meta.url));
const remoteBrowserDist = join(__dirname, "src", "remote", "browser", "dist");

const copyRemoteBrowser = (): Promise<void> =>
  cp(remoteBrowserDist, join(__dirname, "dist", "browser", "dist"), {
    recursive: true,
  });

// eslint-disable-next-line @typescript-eslint/consistent-type-assertions
const pkg = JSON.parse(
  readFileSync(new URL("./package.json", import.meta.url), "utf-8"),
) as {
  version: string;
  exports: Record<string, unknown>;
  dependencies?: Record<string, string>;
  optionalDependencies?: Record<string, string>;
};

// UI-only dependencies: reached exclusively from the terminal layer
// (src/main.tsx and src/ui/**). The library barrel must never pull them in, or
// a consumer embedding the library in a non-terminal host would get a
// terminal-bound graph. `tests/build-guards.test.ts` recomputes this set from
// the actual import sites and fails on drift, so it cannot go stale silently.
// react is included: the barrel no longer re-exports src/ui, so react is
// reached exclusively from the terminal layer. react-dom is absent — only the
// standalone browser bundle (src/remote/browser, own Vite build) imports it, which
// never enters the CLI/library graph.
const uiOnlyDeps = [
  "ink",
  "ansi-escapes",
  "ansi-regex",
  "chalk",
  "cli-table3",
  "fuse.js",
  "marked",
  "marked-terminal",
  "react",
  "shiki",
  "slice-ansi",
  "string-width",
  "supports-hyperlinks",
  "wrap-ansi",
];

const escapeRegExp = (value: string): string =>
  value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

// Matches the package itself and any subpath ("chalk" and "chalk/source/index.js").
const uiOnlyPattern = new RegExp(
  `^(?:${uiOnlyDeps.map(escapeRegExp).join("|")})(?:/|$)`,
);
const uiOnlySet = new Set<string>(uiOnlyDeps);

// CLI build bundles everything (noExternal), so CJS deps (e.g. signal-exit)
// use bare require("assert") which esbuild can't shim in ESM output —
// externalize all Node.js built-ins instead.
const externalizeNodeBuiltinsPlugin: EsbuildPlugin = {
  name: "externalize-node-builtins",
  setup(build) {
    const re = new RegExp(`^(${builtinModules.join("|")})(/.*)?$`);
    build.onResolve({ filter: re }, (args) => ({
      path: args.path,
      external: true,
    }));
    // These packages resolve assets or dependencies relative to their installed modules.
    build.onResolve(
      {
        filter:
          /^(?:just-bash$|sharp(?:\/|$)|quickjs-wasi(?:\/|$)|@anthropic-ai\/sandbox-runtime(?:\/|$)|@vscode\/ripgrep(?:\/|$)|write-file-atomic(?:\/|$)|file-type(?:\/|$)|drizzle-orm(?:\/|$))/,
      },
      (args) => ({
        path: args.path,
        external: true,
      }),
    );
    // Not referenced by src/: ink itself requires it from its devtools entry
    // (ink/build/devtools.js) and declares it a peer dependency. Since the CLI
    // build bundles ink, the resolution happens here, and the peer is not
    // installed — keep it external instead of failing the bundle.
    build.onResolve({ filter: /^react-devtools-core$/ }, () => ({
      path: "react-devtools-core",
      external: true,
    }));
  },
};

const uiDirs = [join(__dirname, "src", "ui") + sep];

// Library-build guard: public entries must never reach the
// terminal layer, neither through a bare ui-only specifier nor through a
// path resolving into src/ui. Failing the build is the point.
//
// The bare-specifier rule only fires because libConfig lists the ui-only
// packages in `noExternal`: tsup registers its own resolver ahead of user
// plugins and auto-externalizes every `dependencies` entry, so without
// `noExternal` those requests are resolved as external before this plugin sees
// them and the guard degrades to dead code.
const banUIOnlyPlugin: EsbuildPlugin = {
  name: "ban-ui-only-deps",
  setup(build) {
    const ban = (importer: string, path: string, kind: string): never => {
      throw new Error(
        `[library-build] ${kind} "${path}" (imported by ${importer || "entry"}) must not be reachable from library entries`,
      );
    };
    build.onResolve({ filter: uiOnlyPattern }, (args) =>
      ban(args.importer, args.path, "ui-only dependency"),
    );
    build.onResolve({ filter: /^@\/ui(\/|$)/ }, (args) =>
      ban(args.importer, args.path, "UI module"),
    );
    build.onResolve({ filter: /^\.\.?\// }, (args) => {
      const resolved = resolve(dirname(args.importer), args.path);
      if (uiDirs.some((directory) => resolved.startsWith(directory))) {
        ban(args.importer, args.path, "UI module");
      }
      return undefined;
    });
  },
};

// Ambiguous-export scan. When two modules reached through `export *` from the
// barrel export the same name, esbuild drops that name from the output without
// any warning, silently shrinking the published API. tsc reports the same
// situation as TS2308, which is what this scan collects.
//
// It runs once the bundle is written (tsup awaits onSuccess inside the build)
// and reads only sources, never dist/lib/index.d.ts: tsup runs the dts worker
// concurrently, so the declaration file is not guaranteed to exist yet.
const AMBIGUOUS_EXPORT_DIAGNOSTIC = 2308;

interface ExportConflict {
  file: string;
  line: number;
  column: number;
  message: string;
}

const findAmbiguousExports = (
  tsconfigPath: string,
  projectRoot: string,
): ExportConflict[] => {
  const nodeRequire = createRequire(import.meta.url);
  // eslint-disable-next-line @typescript-eslint/consistent-type-assertions
  const ts = nodeRequire("typescript") as typeof TypeScript;

  const read = ts.readConfigFile(tsconfigPath, (path) => ts.sys.readFile(path));
  if (read.error) {
    throw new Error(
      `[library-build] cannot read ${tsconfigPath}: ${ts.flattenDiagnosticMessageText(read.error.messageText, " ")}`,
    );
  }
  const parsed = ts.parseJsonConfigFileContent(
    read.config,
    ts.sys,
    projectRoot,
  );
  const program = ts.createProgram({
    rootNames: parsed.fileNames,
    options: parsed.options,
  });

  const srcPrefix = join(projectRoot, "src") + sep;
  const conflicts: ExportConflict[] = [];
  for (const sourceFile of program.getSourceFiles()) {
    if (
      sourceFile.isDeclarationFile ||
      !sourceFile.fileName.startsWith(srcPrefix)
    ) {
      continue;
    }
    for (const diagnostic of program.getSemanticDiagnostics(sourceFile)) {
      if (diagnostic.code !== AMBIGUOUS_EXPORT_DIAGNOSTIC) {
        continue;
      }
      const position = sourceFile.getLineAndCharacterOfPosition(
        diagnostic.start ?? 0,
      );
      conflicts.push({
        file: relative(projectRoot, sourceFile.fileName),
        line: position.line + 1,
        column: position.character + 1,
        message: ts.flattenDiagnosticMessageText(diagnostic.messageText, " "),
      });
    }
  }
  return conflicts;
};

const assertNoAmbiguousExports = (): void => {
  const conflicts = findAmbiguousExports(
    join(__dirname, "tsconfig.build.json"),
    __dirname,
  );
  if (conflicts.length === 0) {
    console.log(
      "[library-build] ambiguous-export scan: no conflicting `export *` names",
    );
    return;
  }
  throw new Error(
    [
      "[library-build] ambiguous exports — a name exported by two `export *` sources is dropped from the bundle without warning:",
      ...conflicts.map(
        (conflict) =>
          `  ${conflict.file}:${conflict.line}:${conflict.column} ${conflict.message}`,
      ),
      "  Resolve each one with an explicit named re-export in the affected module.",
    ].join("\n"),
  );
};

// Keep maintenance commands separate from the runtime so they never load the
// full application graph. `!lib/**` keeps the clean sweep out of the
// library output below — tsup runs an array config concurrently, so a `**/*`
// sweep here races with, and can delete, dist/lib.
const cliConfig: Options = {
  entry: {
    main: "src/cli.ts",
    "image-worker": "src/images/image-worker.ts",
    "bash-worker": "src/tools/bash-worker.ts",
    "grep-worker": "src/tools/grep-worker.ts",
    "code-mode-worker": "src/code-mode/code-mode-worker.ts",
    "sandbox-worker": "src/sandbox/sandbox-worker.ts",
  },
  format: ["esm"],
  env: {
    NODE_ENV: "production",
  },
  platform: "node",
  target: "node22",
  removeNodeProtocol: false,
  outDir: "dist",
  clean: ["!lib/**"],
  minify: true,
  splitting: true,
  banner: {
    js: [
      "#!/usr/bin/env node",
      // Provide a real `require` for bundled CJS modules (e.g. signal-exit)
      // that call require("assert") etc. esbuild's CJS-to-ESM shim checks
      // `typeof require !== "undefined"` and will use this instead of throwing.
      'import { createRequire as __yukinoCreateRequire } from "node:module";',
      "const require = __yukinoCreateRequire(import.meta.url);",
    ].join("\n"),
  },
  noExternal: [/.*/],
  define: { __YUKINO_VERSION__: JSON.stringify(pkg.version) },
  tsconfig: "tsconfig.json",
  esbuildPlugins: [externalizeNodeBuiltinsPlugin],
  onSuccess: copyRemoteBrowser,
};

// Library entry: keeps dependencies external (consumers resolve them from their
// own node_modules), emits bundled d.ts, and must never reach src/ui. outDir is
// nested under dist/ so the two builds' chunk graphs never overwrite each other.
const libraryEntries: Record<string, string> = Object.fromEntries(
  Object.keys(pkg.exports)
    .filter((path) => path !== "./package.json")
    .map((path) => {
      if (path === ".") return ["index", "src/index.ts"];
      const name = path.slice(2);
      return [name, `src/${name}/index.ts`];
    }),
);

const libConfig: Options = {
  entry: {
    ...libraryEntries,
    "image-worker": "src/images/image-worker.ts",
    "bash-worker": "src/tools/bash-worker.ts",
    "grep-worker": "src/tools/grep-worker.ts",
    "code-mode-worker": "src/code-mode/code-mode-worker.ts",
    "sandbox-worker": "src/sandbox/sandbox-worker.ts",
  },
  format: ["esm"],
  platform: "node",
  target: "node22",
  removeNodeProtocol: false,
  env: {
    NODE_ENV: "production",
  },
  outDir: "dist/lib",
  clean: true,
  minify: false,
  splitting: true,
  tsconfig: "tsconfig.build.json",
  define: { __YUKINO_VERSION__: JSON.stringify(pkg.version) },
  // Runtime dependencies stay external, except the ui-only ones: those
  // must reach banUIOnlyPlugin, so a reachable ui-only package fails
  // the build instead of being silently kept as an external import.
  // optionalDependencies (the telemetry stack) are external too: they are
  // loaded lazily behind a guarded dynamic import and degrade to a noop
  // runtime when absent — bundling them would defeat their optionality.
  external: [
    ...Object.keys(pkg.dependencies ?? {}),
    ...Object.keys(pkg.optionalDependencies ?? {}),
  ].filter((dep) => !uiOnlySet.has(dep)),
  noExternal: [uiOnlyPattern, "just-bash/browser"],
  esbuildPlugins: [externalizeNodeBuiltinsPlugin, banUIOnlyPlugin],
  onSuccess: async () => {
    await Promise.resolve();
    assertNoAmbiguousExports();
  },
};

export default defineConfig(() => {
  // tsup creates a TypeScript program per entry directory. Keep declaration
  // inputs together so every public module shares the same type graph.
  const dir = mkdtempSync(join(__dirname, "src", ".dts-"));
  process.once("exit", () => rmSync(dir, { recursive: true, force: true }));
  const entry = Object.fromEntries(
    Object.entries(libraryEntries).map(([name, source]) => {
      const file = join(dir, name + ".ts");
      const target = source.replace(/^src\//u, "../").replace(/\.ts$/u, ".js");
      writeFileSync(file, `export * from "${target}";\n`);
      return [name, file];
    }),
  );
  return [cliConfig, { ...libConfig, dts: { entry } }];
});

// Exported for tests/build-guards.test.ts, which asserts the declared set still
// matches the import sites and that the scan detects an injected conflict.
export {
  cliConfig,
  findAmbiguousExports,
  libConfig,
  uiOnlyDeps as uiOnlyDeps,
  uiOnlyPattern as uiOnlyPattern,
};
