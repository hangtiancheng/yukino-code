import { execFileSync } from "node:child_process";
import {
  existsSync,
  lstatSync,
  mkdirSync,
  readFileSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { mkdtempDisposable } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join, resolve, sep } from "node:path";

import { outputs } from "./generated-file.ts";

function contents(file: string): Buffer | undefined {
  const stat = lstatSync(file, { throwIfNoEntry: false });
  if (!stat) {
    return undefined;
  }
  if (!stat.isFile()) {
    throw new Error(`Expected a regular file: ${file}`);
  }
  return readFileSync(file);
}

// Run imports, fixtures and source hashes against exactly the same Git snapshot.
await using snapshot = await mkdtempDisposable(join(tmpdir(), "yukino-index-"));
const cwd = snapshot.path;
execFileSync("git", ["checkout-index", "--all", `--prefix=${cwd}${sep}`]);
for (const dir of [".", "packages/yukino", "packages/mcp"]) {
  const installed = resolve(dir, "node_modules");
  if (existsSync(installed)) {
    symlinkSync(installed, join(cwd, dir, "node_modules"), "junction");
  }
}
const files = Object.values(outputs).map((path) => ({
  path,
  file: join(cwd, path),
  staged: contents(join(cwd, path)),
}));
execFileSync(process.execPath, ["apps/yukino/scripts/sync-generated.ts"], {
  cwd,
  stdio: "inherit",
});

const changes = [];
for (const { path, file, staged } of files) {
  const generated = readFileSync(file);
  if (staged?.equals(generated)) {
    continue;
  }
  const working = contents(path);
  if (working && !working.equals(generated) && !staged?.equals(working)) {
    throw new Error(
      `Unstaged edits in ${path}. Stage or move them before regenerating.`,
    );
  }
  changes.push({ path, generated });
}
if (changes.length) {
  for (const { path, generated } of changes) {
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, generated);
  }
  execFileSync("git", ["add", "--", ...changes.map((change) => change.path)]);
}
